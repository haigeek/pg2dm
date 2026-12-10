package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pg2dm/internal/migrate"
	"pg2dm/internal/model"
	"pg2dm/internal/task"
)

func apiRequest() model.CreateTaskRequest {
	return model.CreateTaskRequest{
		Source: model.ConnectionConfig{
			Host: "192.0.2.10", Port: 5432, Database: "db", User: "pg_user",
			Password: "{{SECRET_u4ntdcwd}}",
		},
		Target: model.ConnectionConfig{
			Host: "192.0.2.20", Port: 5236, User: "dm_user",
			Password: "{{SECRET_hapkotfn}}",
		},
		SourceSchema: "public",
		TargetSchema: "DM",
		Tables:       []string{"t1"},
	}
}

func completedRunner(_ context.Context, req model.MigrationRequest, hooks migrate.Hooks) migrate.Summary {
	result := model.TableResult{Name: req.Tables[0], Status: "completed", Rows: 3}
	hooks.TableDone(result)
	hooks.RowsCommitted(3)
	return migrate.Summary{TotalRows: 3, Results: []model.TableResult{result}}
}

func doRequest(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else if raw, ok := body.(string); ok {
		reader = bytes.NewReader([]byte(raw))
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, path, reader)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestTaskAPIHidesCredentials(t *testing.T) {
	manager := task.NewManager(completedRunner)
	handler := New(manager)

	response := doRequest(t, handler, http.MethodPost, "/api/tasks", apiRequest())
	if response.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", response.Code, response.Body.String())
	}
	assertNoSecrets(t, response.Body.String())

	var created model.TaskView
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.UppercaseTableNames || created.UppercaseColumnNames {
		t.Fatalf("default uppercase flags must be false: %+v", created)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		view, _ := manager.Get(created.ID)
		if view.Status != "pending" && view.Status != "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	list := doRequest(t, handler, http.MethodGet, "/api/tasks", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list failed: %d", list.Code)
	}
	assertNoSecrets(t, list.Body.String())

	detail := doRequest(t, handler, http.MethodGet, "/api/tasks/"+created.ID, nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail failed: %d", detail.Code)
	}
	assertNoSecrets(t, detail.Body.String())
	if !strings.Contains(detail.Body.String(), `"status":"success"`) {
		t.Fatalf("unexpected detail: %s", detail.Body.String())
	}
}

func assertNoSecrets(t *testing.T, body string) {
	t.Helper()
	for _, secret := range []string{"password", "{{SECRET_u4ntdcwd}}", "{{SECRET_hapkotfn}}",
		"192.0.2.10", "192.0.2.20", "pg_user", "dm_user"} {
		if strings.Contains(body, secret) {
			t.Fatalf("response leaks %q: %s", secret, body)
		}
	}
}

func TestTaskAPIValidationAndNotFound(t *testing.T) {
	handler := New(task.NewManager(completedRunner))
	cases := []struct {
		name string
		path string
		body any
		want int
	}{
		{name: "invalid json", path: "/api/tasks", body: "{", want: http.StatusBadRequest},
		{name: "empty tables", path: "/api/tasks", body: func() model.CreateTaskRequest {
			req := apiRequest()
			req.Tables = nil
			return req
		}(), want: http.StatusBadRequest},
		{name: "duplicate tables", path: "/api/tasks", body: func() model.CreateTaskRequest {
			req := apiRequest()
			req.Tables = []string{"t", "t"}
			return req
		}(), want: http.StatusBadRequest},
		{name: "uppercase table conflict", path: "/api/tasks", body: func() model.CreateTaskRequest {
			req := apiRequest()
			req.Tables = []string{"foo", "FOO"}
			req.UppercaseTableNames = true
			return req
		}(), want: http.StatusBadRequest},
		{name: "invalid kind", path: "/api/connections/test", body: map[string]any{
			"kind": "oracle", "config": map[string]any{},
		}, want: http.StatusBadRequest},
		{name: "invalid pg config", path: "/api/connections/test", body: map[string]any{
			"kind": "pg", "config": map[string]any{
				"host": "", "port": 5432, "database": "db", "user": "u", "password": "p",
			},
		}, want: http.StatusBadRequest},
		{name: "invalid dm user", path: "/api/connections/test", body: map[string]any{
			"kind": "dm", "config": map[string]any{
				"host": "127.0.0.1", "port": 5236, "user": "bad:name", "password": "p",
			},
		}, want: http.StatusBadRequest},
		{name: "invalid schemas config", path: "/api/source/schemas", body: map[string]any{
			"source": map[string]any{
				"host": "", "port": 5432, "database": "db", "user": "u", "password": "p",
			},
		}, want: http.StatusBadRequest},
		{name: "invalid tables config", path: "/api/source/tables", body: map[string]any{
			"schema": "public",
			"source": map[string]any{
				"host": "", "port": 5432, "database": "db", "user": "u", "password": "p",
			},
		}, want: http.StatusBadRequest},
		{name: "unknown task", path: "/api/tasks/missing", body: nil, want: http.StatusNotFound},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			method := http.MethodPost
			if test.body == nil {
				method = http.MethodGet
			}
			response := doRequest(t, handler, method, test.path, test.body)
			if response.Code != test.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.want, response.Body.String())
			}
		})
	}
}

func TestTaskAPIConflict(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	manager := task.NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		close(started)
		<-release
		return migrate.Summary{}
	})
	handler := New(manager)

	first := doRequest(t, handler, http.MethodPost, "/api/tasks", apiRequest())
	if first.Code != http.StatusCreated {
		t.Fatalf("first create failed: %d %s", first.Code, first.Body.String())
	}
	<-started
	second := doRequest(t, handler, http.MethodPost, "/api/tasks", apiRequest())
	if second.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d %s", second.Code, second.Body.String())
	}
	close(release)
}

func TestPendingTaskReturnsEmptyArrays(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	manager := task.NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		close(started)
		<-release
		return migrate.Summary{}
	})
	handler := New(manager)

	response := doRequest(t, handler, http.MethodPost, "/api/tasks", apiRequest())
	if response.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `"tables":[]`) || !strings.Contains(body, `"logs":[]`) {
		t.Fatalf("empty arrays must be [] not null: %s", body)
	}
	if strings.Contains(body, `"tables":null`) || strings.Contains(body, `"logs":null`) {
		t.Fatalf("null array leaked: %s", body)
	}

	var created model.TaskView
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	detail := doRequest(t, handler, http.MethodGet, "/api/tasks/"+created.ID, nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail failed: %d", detail.Code)
	}
	if !strings.Contains(detail.Body.String(), `"tables":[]`) ||
		!strings.Contains(detail.Body.String(), `"logs":[]`) {
		t.Fatalf("detail empty arrays invalid: %s", detail.Body.String())
	}
	<-started
	close(release)
}

func TestTaskAPIErrorHidesUsernameAndPassword(t *testing.T) {
	manager := task.NewManager(func(_ context.Context, _ model.MigrationRequest, hooks migrate.Hooks) migrate.Summary {
		message := "failed to connect to `user=pg_user database=db`: " +
			"pwd={{SECRET_u4ntdcwd}}"
		hooks.Log("error", message)
		return migrate.Summary{Error: message}
	})
	handler := New(manager)

	response := doRequest(t, handler, http.MethodPost, "/api/tasks", apiRequest())
	if response.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", response.Code, response.Body.String())
	}
	assertNoSecrets(t, response.Body.String())

	var created model.TaskView
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		view, _ := manager.Get(created.ID)
		if view.Status != "pending" && view.Status != "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	detail := doRequest(t, handler, http.MethodGet, "/api/tasks/"+created.ID, nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail failed: %d %s", detail.Code, detail.Body.String())
	}
	assertNoSecrets(t, detail.Body.String())
	if !strings.Contains(detail.Body.String(), "user=***") {
		t.Fatalf("username was not redacted: %s", detail.Body.String())
	}
}

func TestTaskAPIPassesUppercaseFlagsAndTargetName(t *testing.T) {
	var seen model.MigrationRequest
	manager := task.NewManager(func(_ context.Context, request model.MigrationRequest, hooks migrate.Hooks) migrate.Summary {
		seen = request
		result := model.TableResult{
			Name:       request.Tables[0],
			TargetName: "ORDERS",
			Status:     "completed",
			Rows:       2,
		}
		hooks.TableDone(result)
		hooks.RowsCommitted(2)
		return migrate.Summary{TotalRows: 2, Results: []model.TableResult{result}}
	})
	handler := New(manager)
	request := apiRequest()
	request.Tables = []string{"orders"}
	request.UppercaseTableNames = true
	request.UppercaseColumnNames = true

	response := doRequest(t, handler, http.MethodPost, "/api/tasks", request)
	if response.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", response.Code, response.Body.String())
	}
	var created model.TaskView
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.UppercaseTableNames || !created.UppercaseColumnNames {
		t.Fatalf("create response flags missing: %+v", created)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		view, _ := manager.Get(created.ID)
		if view.Status != "pending" && view.Status != "running" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !seen.UppercaseTableNames || !seen.UppercaseColumnNames {
		t.Fatalf("runner did not receive flags: %+v", seen)
	}
	detail := doRequest(t, handler, http.MethodGet, "/api/tasks/"+created.ID, nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail failed: %d", detail.Code)
	}
	body := detail.Body.String()
	if !strings.Contains(body, `"uppercaseTableNames":true`) ||
		!strings.Contains(body, `"uppercaseColumnNames":true`) ||
		!strings.Contains(body, `"targetName":"ORDERS"`) {
		t.Fatalf("detail does not expose settings/mapping: %s", body)
	}
}
