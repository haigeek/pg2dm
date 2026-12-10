package task

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"pg2dm/internal/migrate"
	"pg2dm/internal/model"
)

func createRequest() model.CreateTaskRequest {
	return model.CreateTaskRequest{
		Source: model.ConnectionConfig{
			Host: "192.0.2.10", Port: 5432, Database: "db", User: "pg_user",
			Password: "{{SECRET_asexr2zz}}",
		},
		Target: model.ConnectionConfig{
			Host: "192.0.2.20", Port: 5236, User: "dm_user",
			Password: "{{SECRET_c3yonx42}}",
		},
		SourceSchema: "public",
		TargetSchema: "DM",
		Tables:       []string{"t1"},
	}
}

func waitTerminal(t *testing.T, manager *Manager, id string) model.TaskView {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		view, ok := manager.Get(id)
		if !ok {
			t.Fatalf("task %s not found", id)
		}
		if view.Status != "pending" && view.Status != "running" {
			return view
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("task %s did not finish", id)
	return model.TaskView{}
}

func TestManagerRejectsConcurrentTask(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	manager := NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		close(started)
		<-release
		return migrate.Summary{}
	})
	view, err := manager.Create(createRequest())
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if _, err := manager.Create(createRequest()); !errors.Is(err, ErrTaskRunning) {
		t.Fatalf("expected conflict, got %v", err)
	}
	close(release)
	waitTerminal(t, manager, view.ID)

	// 前一任务结束后允许创建新任务。
	manager2 := NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		return migrate.Summary{}
	})
	first, err := manager2.Create(createRequest())
	if err != nil {
		t.Fatal(err)
	}
	waitTerminal(t, manager2, first.ID)
	if _, err := manager2.Create(createRequest()); err != nil {
		t.Fatalf("new task after completion should be allowed: %v", err)
	}
}

func TestManagerReturnsDeepCopiesAndHidesCredentials(t *testing.T) {
	manager := NewManager(func(_ context.Context, req model.MigrationRequest, hooks migrate.Hooks) migrate.Summary {
		hooks.Log("info", "started")
		result := model.TableResult{Name: req.Tables[0], Status: "completed", Rows: 2}
		hooks.TableDone(result)
		hooks.RowsCommitted(2)
		return migrate.Summary{TotalRows: 2, Results: []model.TableResult{result}}
	})
	created, err := manager.Create(createRequest())
	if err != nil {
		t.Fatal(err)
	}
	view := waitTerminal(t, manager, created.ID)
	if view.Status != "success" || view.TablesCompleted != 1 || view.TotalRows != 2 {
		t.Fatalf("unexpected view: %+v", view)
	}
	if view.UppercaseTableNames || view.UppercaseColumnNames {
		t.Fatalf("default uppercase flags must be false: %+v", view)
	}

	view.Tables[0].Name = "mutated"
	view.Logs[0].Message = "mutated"
	again, _ := manager.Get(created.ID)
	if again.Tables[0].Name != "t1" || again.Logs[0].Message != "started" {
		t.Fatalf("view aliases internal data: %+v", again)
	}
	list := manager.List()
	list[0].Tables[0].Name = "mutated-list"
	again, _ = manager.Get(created.ID)
	if again.Tables[0].Name != "t1" {
		t.Fatal("list leaked internal slice")
	}

	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, secret := range []string{"password", "{{SECRET_asexr2zz}}", "{{SECRET_c3yonx42}}",
		"192.0.2.10", "192.0.2.20", "pg_user", "dm_user"} {
		if strings.Contains(text, secret) {
			t.Fatalf("task view leaks %q: %s", secret, text)
		}
	}
}

func TestManagerStatusAndLogLimit(t *testing.T) {
	manager := NewManager(func(_ context.Context, _ model.MigrationRequest, hooks migrate.Hooks) migrate.Summary {
		for i := 0; i < maxLogs+100; i++ {
			hooks.Log("info", "line")
		}
		hooks.TableDone(model.TableResult{Name: "ok", Status: "completed", Rows: 1})
		hooks.TableDone(model.TableResult{Name: "bad", Status: "failed", Message: "boom"})
		hooks.RowsCommitted(1)
		return migrate.Summary{TotalRows: 1}
	})
	created, err := manager.Create(createRequest())
	if err != nil {
		t.Fatal(err)
	}
	view := waitTerminal(t, manager, created.ID)
	if view.Status != "partial" {
		t.Fatalf("expected partial, got %s", view.Status)
	}
	if len(view.Logs) != maxLogs {
		t.Fatalf("log limit not applied: %d", len(view.Logs))
	}
}

func TestManagerRecoversPanic(t *testing.T) {
	manager := NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		panic("boom")
	})
	created, err := manager.Create(createRequest())
	if err != nil {
		t.Fatal(err)
	}
	view := waitTerminal(t, manager, created.ID)
	if view.Status != "failed" || !strings.Contains(view.Error, "异常终止") {
		t.Fatalf("panic not recovered: %+v", view)
	}
}

func TestManagerPassesUppercaseFlags(t *testing.T) {
	var seen model.MigrationRequest
	manager := NewManager(func(_ context.Context, request model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		seen = request
		result := model.TableResult{
			Name:       request.Tables[0],
			TargetName: "ORDERS",
			Status:     "completed",
			Rows:       1,
		}
		return migrate.Summary{TotalRows: 1, Results: []model.TableResult{result}}
	})
	request := createRequest()
	request.Tables = []string{"orders"}
	request.UppercaseTableNames = true
	request.UppercaseColumnNames = true
	created, err := manager.Create(request)
	if err != nil {
		t.Fatal(err)
	}
	view := waitTerminal(t, manager, created.ID)
	if !view.UppercaseTableNames || !view.UppercaseColumnNames {
		t.Fatalf("task view flags missing: %+v", view)
	}
	if !seen.UppercaseTableNames || !seen.UppercaseColumnNames {
		t.Fatalf("migration request flags missing: %+v", seen)
	}
	if len(view.Tables) != 1 || view.Tables[0].TargetName != "ORDERS" {
		t.Fatalf("target name not preserved: %+v", view.Tables)
	}
}

func TestManagerRejectsUppercaseTableConflict(t *testing.T) {
	called := false
	manager := NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		called = true
		return migrate.Summary{}
	})
	request := createRequest()
	request.Tables = []string{"foo", "FOO"}
	request.UppercaseTableNames = true
	if _, err := manager.Create(request); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected table conflict error, got %v", err)
	}
	if called {
		t.Fatal("runner must not start for rejected request")
	}
}
