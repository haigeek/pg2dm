package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pg2dm/internal/datasource"
	"pg2dm/internal/migrate"
	"pg2dm/internal/model"
	"pg2dm/internal/task"
)

func newDataSourceHandler(t *testing.T) (http.Handler, *datasource.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "datasources.json")
	store, err := datasource.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	manager := task.NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		return migrate.Summary{}
	})
	return NewWithDataSources(manager, store), store, path
}

func dataSourceBody(name, kind, password string, includePassword bool) map[string]any {
	config := map[string]any{
		"host":     "127.0.0.1",
		"port":     5432,
		"database": "pgdb",
		"user":     "postgres",
	}
	if kind == "dm" {
		config["port"] = 5236
		config["database"] = ""
		config["user"] = "SYSDBA"
	}
	if includePassword {
		config["password"] = password
	}
	return map[string]any{"name": name, "kind": kind, "config": config}
}

func TestDataSourceCRUDAndPasswordSemantics(t *testing.T) {
	handler, _, _ := newDataSourceHandler(t)
	secret := "{{SECRET_w5m3t7yc}}"

	empty := doRequest(t, handler, http.MethodGet, "/api/datasources", nil)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"datasources":[]`) {
		t.Fatalf("empty list invalid: %d %s", empty.Code, empty.Body.String())
	}

	created := doRequest(t, handler, http.MethodPost, "/api/datasources",
		dataSourceBody("primary pg", "pg", secret, true))
	if created.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", created.Code, created.Body.String())
	}
	if strings.Contains(created.Body.String(), secret) || strings.Contains(created.Body.String(), "password") {
		t.Fatalf("create response leaked password: %s", created.Body.String())
	}
	var summary datasource.Summary
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.ID == "" || !summary.HasPassword || summary.Name != "primary pg" {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	list := doRequest(t, handler, http.MethodGet, "/api/datasources", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list failed: %d", list.Code)
	}
	if strings.Contains(list.Body.String(), secret) || strings.Contains(list.Body.String(), "password") {
		t.Fatalf("list leaked password: %s", list.Body.String())
	}
	var listPayload struct {
		DataSources []datasource.Summary `json:"datasources"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listPayload); err != nil {
		t.Fatal(err)
	}
	if len(listPayload.DataSources) != 1 || !listPayload.DataSources[0].HasPassword {
		t.Fatalf("unexpected list: %+v", listPayload)
	}

	filtered := doRequest(t, handler, http.MethodGet, "/api/datasources?kind=pg", nil)
	if filtered.Code != http.StatusOK || !strings.Contains(filtered.Body.String(), summary.ID) {
		t.Fatalf("pg filter failed: %d %s", filtered.Code, filtered.Body.String())
	}
	emptyDM := doRequest(t, handler, http.MethodGet, "/api/datasources?kind=dm", nil)
	if emptyDM.Code != http.StatusOK || !strings.Contains(emptyDM.Body.String(), `"datasources":[]`) {
		t.Fatalf("dm filter failed: %d %s", emptyDM.Code, emptyDM.Body.String())
	}
	if invalidKind := doRequest(t, handler, http.MethodGet, "/api/datasources?kind=oracle", nil); invalidKind.Code != http.StatusBadRequest {
		t.Fatalf("invalid kind status = %d", invalidKind.Code)
	}

	detailResponse := doRequest(t, handler, http.MethodGet, "/api/datasources/"+summary.ID, nil)
	if detailResponse.Code != http.StatusOK {
		t.Fatalf("detail failed: %d %s", detailResponse.Code, detailResponse.Body.String())
	}
	var detail datasource.DataSource
	if err := json.Unmarshal(detailResponse.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Config.Password != secret || detail.Config.Port != 5432 {
		t.Fatalf("detail config mismatch: %+v", detail)
	}

	preserve := doRequest(t, handler, http.MethodPut, "/api/datasources/"+summary.ID,
		dataSourceBody("renamed pg", "pg", "", false))
	if preserve.Code != http.StatusOK {
		t.Fatalf("preserve update failed: %d %s", preserve.Code, preserve.Body.String())
	}
	if strings.Contains(preserve.Body.String(), secret) || strings.Contains(preserve.Body.String(), "password") {
		t.Fatalf("update response leaked password: %s", preserve.Body.String())
	}
	detailResponse = doRequest(t, handler, http.MethodGet, "/api/datasources/"+summary.ID, nil)
	_ = json.Unmarshal(detailResponse.Body.Bytes(), &detail)
	if detail.Name != "renamed pg" || detail.Config.Password != secret {
		t.Fatalf("omitted password was not preserved: %+v", detail)
	}

	cleared := doRequest(t, handler, http.MethodPut, "/api/datasources/"+summary.ID,
		dataSourceBody("renamed pg", "pg", "", true))
	if cleared.Code != http.StatusOK {
		t.Fatalf("clear password failed: %d %s", cleared.Code, cleared.Body.String())
	}
	detailResponse = doRequest(t, handler, http.MethodGet, "/api/datasources/"+summary.ID, nil)
	_ = json.Unmarshal(detailResponse.Body.Bytes(), &detail)
	if detail.Config.Password != "" {
		t.Fatal("explicit empty password did not clear")
	}

	deleted := doRequest(t, handler, http.MethodDelete, "/api/datasources/"+summary.ID, nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete failed: %d %s", deleted.Code, deleted.Body.String())
	}
	if missing := doRequest(t, handler, http.MethodGet, "/api/datasources/"+summary.ID, nil); missing.Code != http.StatusNotFound {
		t.Fatalf("deleted detail status = %d", missing.Code)
	}
}

func TestDataSourceValidationConflictsAndMissingIDs(t *testing.T) {
	handler, _, _ := newDataSourceHandler(t)

	if response := doRequest(t, handler, http.MethodPost, "/api/datasources", "{"); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d", response.Code)
	}
	if response := doRequest(t, handler, http.MethodPost, "/api/datasources",
		map[string]any{"name": "", "kind": "pg", "config": map[string]any{}}); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid record status = %d", response.Code)
	}
	if response := doRequest(t, handler, http.MethodPost, "/api/datasources",
		map[string]any{"name": "x", "kind": "oracle", "config": map[string]any{}}); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid kind status = %d", response.Code)
	}
	extra := `{"name":"x","kind":"pg","config":{"host":"127.0.0.1","port":5432,"database":"db","user":"u","password":"p","extra":1}}`
	if response := doRequest(t, handler, http.MethodPost, "/api/datasources", extra); response.Code != http.StatusBadRequest {
		t.Fatalf("extra field status = %d %s", response.Code, response.Body.String())
	}

	first := doRequest(t, handler, http.MethodPost, "/api/datasources",
		dataSourceBody("duplicate", "pg", "p", true))
	if first.Code != http.StatusCreated {
		t.Fatalf("first create failed: %d %s", first.Code, first.Body.String())
	}
	second := doRequest(t, handler, http.MethodPost, "/api/datasources",
		dataSourceBody("duplicate", "dm", "p", true))
	if second.Code != http.StatusConflict {
		t.Fatalf("duplicate name status = %d %s", second.Code, second.Body.String())
	}

	var created datasource.Summary
	_ = json.Unmarshal(first.Body.Bytes(), &created)
	if response := doRequest(t, handler, http.MethodGet, "/api/datasources/missing", nil); response.Code != http.StatusNotFound {
		t.Fatalf("missing get status = %d", response.Code)
	}
	if response := doRequest(t, handler, http.MethodPut, "/api/datasources/missing",
		dataSourceBody("missing", "pg", "p", true)); response.Code != http.StatusNotFound {
		t.Fatalf("missing update status = %d", response.Code)
	}
	if response := doRequest(t, handler, http.MethodDelete, "/api/datasources/missing", nil); response.Code != http.StatusNotFound {
		t.Fatalf("missing delete status = %d", response.Code)
	}
	if response := doRequest(t, handler, http.MethodPut, "/api/datasources/"+created.ID,
		dataSourceBody("duplicate", "pg", "p", true)); response.Code != http.StatusOK {
		t.Fatalf("self update should succeed: %d %s", response.Code, response.Body.String())
	}
}

func TestDataSourceWriteFailureReturns500WithoutDetails(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only directories")
	}
	path := filepath.Join(t.TempDir(), "data", "datasources.json")
	store, err := datasource.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	manager := task.NewManager(func(_ context.Context, _ model.MigrationRequest, _ migrate.Hooks) migrate.Summary {
		return migrate.Summary{}
	})
	handler := NewWithDataSources(manager, store)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Dir(path), 0o700)

	response := doRequest(t, handler, http.MethodPost, "/api/datasources",
		dataSourceBody("write failed", "pg", "secret", true))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("write failure status = %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "secret") || strings.Contains(response.Body.String(), "datasources.json") {
		t.Fatalf("write failure leaked details: %s", response.Body.String())
	}
}
