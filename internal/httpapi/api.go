package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"pg2dm/internal/datasource"
	"pg2dm/internal/dm"
	"pg2dm/internal/model"
	"pg2dm/internal/pg"
	"pg2dm/internal/task"
)

type Server struct {
	manager     *task.Manager
	dataSources *datasource.Store
}

func New(manager *task.Manager) http.Handler {
	return newHandler(manager, nil)
}

func NewWithDataSources(manager *task.Manager, store *datasource.Store) http.Handler {
	return newHandler(manager, store)
}

func newHandler(manager *task.Manager, store *datasource.Store) http.Handler {
	server := &Server{manager: manager, dataSources: store}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/connections/test", server.testConnection)
	mux.HandleFunc("POST /api/source/schemas", server.schemas)
	mux.HandleFunc("POST /api/source/tables", server.tables)
	mux.HandleFunc("POST /api/tasks", server.createTask)
	mux.HandleFunc("GET /api/tasks", server.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", server.getTask)
	if store != nil {
		mux.HandleFunc("GET /api/datasources", server.listDataSources)
		mux.HandleFunc("POST /api/datasources", server.createDataSource)
		mux.HandleFunc("GET /api/datasources/{id}", server.getDataSource)
		mux.HandleFunc("PUT /api/datasources/{id}", server.updateDataSource)
		mux.HandleFunc("DELETE /api/datasources/{id}", server.deleteDataSource)
	}
	return mux
}

func (server *Server) testConnection(writer http.ResponseWriter, request *http.Request) {
	var payload model.TestConnectionRequest
	if !decodeJSON(writer, request, &payload) {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(payload.Kind))
	requestContext, cancel := context.WithTimeout(request.Context(), 12*time.Second)
	defer cancel()

	switch kind {
	case "pg":
		if err := model.ValidateConnection(payload.Config, true); err != nil {
			writeError(writer, http.StatusBadRequest, "PG 连接参数无效: "+err.Error())
			return
		}
		source, err := pg.Open(requestContext, payload.Config)
		if err != nil {
			writeJSON(writer, http.StatusOK, model.TestConnectionResponse{OK: false, Message: err.Error()})
			return
		}
		_ = source.Close()
	case "dm":
		if _, err := dm.BuildDSN(payload.Config); err != nil {
			writeError(writer, http.StatusBadRequest, "DM 连接参数无效: "+err.Error())
			return
		}
		target, err := dm.Open(requestContext, payload.Config)
		if err != nil {
			writeJSON(writer, http.StatusOK, model.TestConnectionResponse{OK: false, Message: err.Error()})
			return
		}
		_ = target.Close()
	default:
		writeError(writer, http.StatusBadRequest, "kind 必须是 pg 或 dm")
		return
	}
	writeJSON(writer, http.StatusOK, model.TestConnectionResponse{OK: true, Message: "连接成功"})
}

func (server *Server) schemas(writer http.ResponseWriter, request *http.Request) {
	var payload model.SchemasRequest
	if !decodeJSON(writer, request, &payload) {
		return
	}
	if err := model.ValidateConnection(payload.Source, true); err != nil {
		writeError(writer, http.StatusBadRequest, "源连接参数无效: "+err.Error())
		return
	}
	requestContext, cancel := context.WithTimeout(request.Context(), 15*time.Second)
	defer cancel()
	source, err := pg.Open(requestContext, payload.Source)
	if err != nil {
		writeError(writer, http.StatusBadGateway, err.Error())
		return
	}
	defer source.Close()
	schemas, err := source.Schemas(requestContext)
	if err != nil {
		writeError(writer, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, model.SchemasResponse{Schemas: schemas})
}

func (server *Server) tables(writer http.ResponseWriter, request *http.Request) {
	var payload model.TablesRequest
	if !decodeJSON(writer, request, &payload) {
		return
	}
	if err := model.ValidateConnection(payload.Source, true); err != nil {
		writeError(writer, http.StatusBadRequest, "源连接参数无效: "+err.Error())
		return
	}
	if err := model.ValidateIdentifier(payload.Schema, "schema"); err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	requestContext, cancel := context.WithTimeout(request.Context(), 15*time.Second)
	defer cancel()
	source, err := pg.Open(requestContext, payload.Source)
	if err != nil {
		writeError(writer, http.StatusBadGateway, err.Error())
		return
	}
	defer source.Close()
	tables, err := source.Tables(requestContext, payload.Schema)
	if err != nil {
		writeError(writer, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, model.TablesResponse{Tables: tables})
}

func (server *Server) createTask(writer http.ResponseWriter, request *http.Request) {
	var payload model.CreateTaskRequest
	if !decodeJSON(writer, request, &payload) {
		return
	}
	view, err := server.manager.Create(payload)
	if err != nil {
		if errors.Is(err, task.ErrTaskRunning) {
			writeError(writer, http.StatusConflict, err.Error())
			return
		}
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(writer, http.StatusCreated, view)
}

func (server *Server) listTasks(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, model.TaskListResponse{Tasks: server.manager.List()})
}

func (server *Server) getTask(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	if id == "" {
		writeError(writer, http.StatusBadRequest, "任务 ID 不能为空")
		return
	}
	view, ok := server.manager.Get(id)
	if !ok {
		writeError(writer, http.StatusNotFound, "任务不存在")
		return
	}
	writeJSON(writer, http.StatusOK, view)
}

func (server *Server) listDataSources(writer http.ResponseWriter, request *http.Request) {
	kind := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("kind")))
	if kind != "" && kind != "pg" && kind != "dm" {
		writeError(writer, http.StatusBadRequest, "kind 必须是 pg 或 dm")
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		DataSources []datasource.Summary `json:"datasources"`
	}{DataSources: server.dataSources.List(kind)})
}

func (server *Server) getDataSource(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	if id == "" {
		writeError(writer, http.StatusNotFound, "数据源不存在")
		return
	}
	item, exists := server.dataSources.Get(id)
	if !exists {
		writeError(writer, http.StatusNotFound, "数据源不存在")
		return
	}
	writeJSON(writer, http.StatusOK, item)
}

func (server *Server) createDataSource(writer http.ResponseWriter, request *http.Request) {
	var input datasource.Input
	if !decodeJSON(writer, request, &input) {
		return
	}
	summary, err := server.dataSources.Create(input)
	if err != nil {
		writeDataSourceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusCreated, summary)
}

func (server *Server) updateDataSource(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	if id == "" {
		writeError(writer, http.StatusNotFound, "数据源不存在")
		return
	}
	var input datasource.Input
	if !decodeJSON(writer, request, &input) {
		return
	}
	summary, err := server.dataSources.Update(id, input)
	if err != nil {
		writeDataSourceError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, summary)
}

func (server *Server) deleteDataSource(writer http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	if id == "" {
		writeError(writer, http.StatusNotFound, "数据源不存在")
		return
	}
	if err := server.dataSources.Delete(id); err != nil {
		writeDataSourceError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func writeDataSourceError(writer http.ResponseWriter, err error) {
	var validation *datasource.ValidationError
	switch {
	case errors.Is(err, datasource.ErrNotFound):
		writeError(writer, http.StatusNotFound, "数据源不存在")
	case errors.Is(err, datasource.ErrDuplicateName):
		writeError(writer, http.StatusConflict, "数据源名称已存在")
	case errors.As(err, &validation):
		writeError(writer, http.StatusBadRequest, validation.Error())
	default:
		// 存储路径、权限等内部错误不返回给前端，但必须留在服务端日志中便于排查。
		log.Printf("数据源存储操作失败: %v", err)
		writeError(writer, http.StatusInternalServerError, "数据源存储操作失败")
	}
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		writeError(writer, http.StatusBadRequest, "请求 JSON 无效: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(writer, http.StatusBadRequest, "请求 JSON 只能包含一个对象")
		return false
	}
	return true
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, model.ErrorResponse{Error: message})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
