package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"pg2dm/internal/migrate"
	"pg2dm/internal/model"
	"pg2dm/internal/secret"
)

const maxLogs = 800

var ErrTaskRunning = errors.New("已有迁移任务正在运行，请等待完成")

type RunnerFunc func(ctx context.Context, request model.MigrationRequest, hooks migrate.Hooks) migrate.Summary

type task struct {
	view    model.TaskView
	source  model.ConnectionConfig
	target  model.ConnectionConfig
	request model.MigrationRequest
}

type Manager struct {
	mu       sync.Mutex
	tasks    map[string]*task
	order    []string
	activeID string
	run      RunnerFunc
}

func NewManager(run RunnerFunc) *Manager {
	return &Manager{
		tasks: make(map[string]*task),
		run:   run,
	}
}

func (manager *Manager) Create(request model.CreateTaskRequest) (model.TaskView, error) {
	if err := validateCreate(request); err != nil {
		return model.TaskView{}, err
	}

	manager.mu.Lock()
	if manager.activeID != "" {
		if current, ok := manager.tasks[manager.activeID]; ok &&
			(current.view.Status == "pending" || current.view.Status == "running") {
			manager.mu.Unlock()
			return model.TaskView{}, ErrTaskRunning
		}
		manager.activeID = ""
	}

	id := newID()
	now := time.Now().UTC()
	view := model.TaskView{
		ID:                   id,
		Status:               "pending",
		CreatedAt:            now,
		SourceSchema:         request.SourceSchema,
		TargetSchema:         request.TargetSchema,
		TablesRequested:      len(request.Tables),
		UppercaseTableNames:  request.UppercaseTableNames,
		UppercaseColumnNames: request.UppercaseColumnNames,
		Tables:               make([]model.TableResult, 0, len(request.Tables)),
		Logs:                 make([]model.LogEntry, 0),
	}
	internal := &task{
		view:   view,
		source: request.Source,
		target: request.Target,
		request: model.MigrationRequest{
			Source:               request.Source,
			Target:               request.Target,
			SourceSchema:         request.SourceSchema,
			TargetSchema:         request.TargetSchema,
			Tables:               append([]string(nil), request.Tables...),
			UppercaseTableNames:  request.UppercaseTableNames,
			UppercaseColumnNames: request.UppercaseColumnNames,
		},
	}
	manager.tasks[id] = internal
	manager.order = append(manager.order, id)
	manager.activeID = id
	manager.mu.Unlock()

	go manager.execute(id)
	return snapshot(view), nil
}

func validateCreate(request model.CreateTaskRequest) error {
	if err := model.ValidateConnection(request.Source, true); err != nil {
		return fmt.Errorf("源连接: %w", err)
	}
	if err := model.ValidateConnection(request.Target, false); err != nil {
		return fmt.Errorf("目标连接: %w", err)
	}
	if err := model.ValidateIdentifier(request.SourceSchema, "源 schema"); err != nil {
		return err
	}
	if err := model.ValidateIdentifier(request.TargetSchema, "目标 schema"); err != nil {
		return err
	}
	if err := model.ValidateTables(request.Tables); err != nil {
		return err
	}
	return migrate.ValidateTargetTableNames(request.Tables, request.UppercaseTableNames)
}

func (manager *Manager) execute(id string) {
	manager.mu.Lock()
	current, ok := manager.tasks[id]
	if !ok {
		manager.mu.Unlock()
		return
	}
	now := time.Now().UTC()
	current.view.Status = "running"
	current.view.StartedAt = &now
	request := current.request
	source, target := current.source, current.target
	manager.mu.Unlock()

	hooks := migrate.Hooks{
		Log: func(level, message string) {
			manager.appendLog(id, level, sanitize(message, source, target))
		},
		RowsCommitted: func(total int64) {
			manager.mu.Lock()
			if currentTask, exists := manager.tasks[id]; exists {
				currentTask.view.TotalRows = total
			}
			manager.mu.Unlock()
		},
		TableDone: func(result model.TableResult) {
			result.Message = sanitize(result.Message, source, target)
			manager.tableDone(id, result)
		},
	}

	var summary migrate.Summary
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				summary.Error = fmt.Sprintf("迁移任务异常终止: %v", recovered)
			}
		}()
		// 后台任务不能使用 HTTP 请求 context，否则请求结束后迁移会被取消。
		summary = manager.run(context.Background(), request, hooks)
	}()
	manager.finish(id, summary, source, target)
}

func (manager *Manager) tableDone(id string, result model.TableResult) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	current, ok := manager.tasks[id]
	if !ok {
		return
	}
	for _, existing := range current.view.Tables {
		if existing.Name == result.Name {
			return
		}
	}
	current.view.Tables = append(current.view.Tables, result)
	switch result.Status {
	case "completed":
		current.view.TablesCompleted++
	case "skipped":
		current.view.TablesSkipped++
	case "failed":
		current.view.TablesFailed++
	}
}

func (manager *Manager) appendLog(id, level, message string) {
	message = truncate(message, 2000)
	manager.mu.Lock()
	defer manager.mu.Unlock()
	current, ok := manager.tasks[id]
	if !ok {
		return
	}
	if len(current.view.Logs) >= maxLogs {
		current.view.Logs = current.view.Logs[1:]
	}
	current.view.Logs = append(current.view.Logs, model.LogEntry{
		Time:    time.Now().UTC(),
		Level:   level,
		Message: message,
	})
}

func (manager *Manager) finish(id string, summary migrate.Summary, source, target model.ConnectionConfig) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	current, ok := manager.tasks[id]
	if !ok {
		return
	}

	// 兼容测试或异常路径中未触发 TableDone 的执行器。
	for _, result := range summary.Results {
		found := false
		for _, existing := range current.view.Tables {
			if existing.Name == result.Name {
				found = true
				break
			}
		}
		if !found {
			result.Message = sanitize(result.Message, source, target)
			current.view.Tables = append(current.view.Tables, result)
			switch result.Status {
			case "completed":
				current.view.TablesCompleted++
			case "skipped":
				current.view.TablesSkipped++
			case "failed":
				current.view.TablesFailed++
			}
		}
	}

	now := time.Now().UTC()
	current.view.FinishedAt = &now
	current.view.TotalRows = summary.TotalRows
	current.view.Error = sanitize(summary.Error, source, target)
	switch {
	case current.view.Error != "":
		current.view.Status = "failed"
	case current.view.TablesFailed > 0 && current.view.TablesCompleted == 0:
		current.view.Status = "failed"
	case current.view.TablesFailed > 0:
		current.view.Status = "partial"
	default:
		current.view.Status = "success"
	}
	if manager.activeID == id {
		manager.activeID = ""
	}
}

func (manager *Manager) List() []model.TaskView {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	result := make([]model.TaskView, 0, len(manager.order))
	for index := len(manager.order) - 1; index >= 0; index-- {
		if current, ok := manager.tasks[manager.order[index]]; ok {
			result = append(result, snapshot(current.view))
		}
	}
	return result
}

func (manager *Manager) Get(id string) (model.TaskView, bool) {
	manager.mu.Lock()
	defer manager.mu.Unlock()
	current, ok := manager.tasks[id]
	if !ok {
		return model.TaskView{}, false
	}
	return snapshot(current.view), true
}

func snapshot(view model.TaskView) model.TaskView {
	result := view
	// 使用 make+copy 而不是 append(nil, ...)，保证空数组序列化为 [] 而不是 null。
	result.Tables = make([]model.TableResult, len(view.Tables))
	copy(result.Tables, view.Tables)
	result.Logs = make([]model.LogEntry, len(view.Logs))
	copy(result.Logs, view.Logs)
	if view.StartedAt != nil {
		value := *view.StartedAt
		result.StartedAt = &value
	}
	if view.FinishedAt != nil {
		value := *view.FinishedAt
		result.FinishedAt = &value
	}
	if result.StartedAt != nil {
		end := time.Now().UTC()
		if result.FinishedAt != nil {
			end = *result.FinishedAt
		}
		result.DurationMs = end.Sub(*result.StartedAt).Milliseconds()
	}
	return result
}

func sanitize(message string, configs ...model.ConnectionConfig) string {
	for _, cfg := range configs {
		message = secret.Sanitize(message, cfg)
	}
	return message
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func newID() string {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err == nil {
		return hex.EncodeToString(buf)
	}
	return fmt.Sprintf("%x", time.Now().UnixNano())
}
