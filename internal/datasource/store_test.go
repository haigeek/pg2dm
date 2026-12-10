package datasource

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func stringPointer(value string) *string {
	return &value
}

func pgInput(name, password string) Input {
	return Input{
		Name: name,
		Kind: "pg",
		Config: InputConfig{
			Host:     "127.0.0.1",
			Port:     5432,
			Database: "pgdb",
			User:     "postgres",
			Password: stringPointer(password),
		},
	}
}

func dmInput(name, password string) Input {
	return Input{
		Name: name,
		Kind: "dm",
		Config: InputConfig{
			Host:     "127.0.0.1",
			Port:     5236,
			Database: "",
			User:     "SYSDBA",
			Password: stringPointer(password),
		},
	}
}

func TestStoreCRUDPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "datasources.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.List("")) != 0 {
		t.Fatal("new store should be empty")
	}

	created, err := store.Create(pgInput("primary pg", "pg-secret"))
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || !created.HasPassword {
		t.Fatalf("unexpected summary: %+v", created)
	}
	assertMode(t, path, 0o600)
	assertMode(t, filepath.Dir(path), 0o700)

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	item, exists := reopened.Get(created.ID)
	if !exists || item.Config.Password != "pg-secret" || item.Config.Database != "pgdb" {
		t.Fatalf("persisted item mismatch: %+v", item)
	}

	update := pgInput("renamed pg", "ignored")
	update.Config.Password = nil
	updated, err := reopened.Update(created.ID, update)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "renamed pg" {
		t.Fatalf("name not updated: %+v", updated)
	}
	item, _ = reopened.Get(created.ID)
	if item.Config.Password != "pg-secret" {
		t.Fatal("omitted password should be preserved")
	}

	clear := pgInput("renamed pg", "")
	if _, err := reopened.Update(created.ID, clear); err != nil {
		t.Fatal(err)
	}
	item, _ = reopened.Get(created.ID)
	if item.Config.Password != "" {
		t.Fatal("explicit empty password should clear")
	}

	if err := reopened.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	reopenedAgain, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopenedAgain.List("")) != 0 {
		t.Fatal("deleted datasource should not reappear")
	}
}

func TestStoreRejectsDuplicateNameAndValidatesInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "datasources.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(pgInput("shared", "p")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(dmInput("shared", "p")); !errors.Is(err, ErrDuplicateName) {
		t.Fatalf("expected duplicate name, got %v", err)
	}

	invalidName := strings.Repeat("名", 101)
	if _, err := store.Create(pgInput(invalidName, "p")); err == nil {
		t.Fatal("expected long name error")
	}
	invalidKind := pgInput("bad kind", "p")
	invalidKind.Kind = "oracle"
	if _, err := store.Create(invalidKind); err == nil {
		t.Fatal("expected invalid kind error")
	}
	missingDatabase := pgInput("no db", "p")
	missingDatabase.Config.Database = ""
	if _, err := store.Create(missingDatabase); err == nil {
		t.Fatal("expected missing PG database error")
	}
	badDMUser := dmInput("bad dm", "p")
	badDMUser.Config.User = "bad:user"
	if _, err := store.Create(badDMUser); err == nil {
		t.Fatal("expected invalid DM user error")
	}

	trimmed, err := store.Create(pgInput("  trimmed  ", "p"))
	if err != nil {
		t.Fatal(err)
	}
	if trimmed.Name != "trimmed" {
		t.Fatalf("name not trimmed: %q", trimmed.Name)
	}
	spaced := pgInput("spaced", "  secret  ")
	spaced.Config.Host = " 127.0.0.1 "
	spaced.Config.Database = " pgdb "
	spaced.Config.User = " postgres "
	created, err := store.Create(spaced)
	if err != nil {
		t.Fatal(err)
	}
	item, _ := store.Get(created.ID)
	if item.Config.Host != "127.0.0.1" || item.Config.Database != "pgdb" || item.Config.User != "postgres" {
		t.Fatalf("config fields not trimmed: %+v", item.Config)
	}
	if item.Config.Password != "  secret  " {
		t.Fatalf("password must not be trimmed: %q", item.Config.Password)
	}
}

func TestStoreLoadFailuresDoNotRewriteFile(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{name: "corrupt json", content: "{not-json"},
		{name: "unknown field", content: `{"version":1,"datasource":[]}`},
		{name: "missing datasources", content: `{"version":1}`},
		{name: "null datasources", content: `{"version":1,"datasources":null}`},
		{name: "unsupported version", content: `{"version":2,"datasources":[]}`},
		{name: "duplicate id", content: `{"version":1,"datasources":[
			{"id":"same","name":"one","kind":"pg","config":{"host":"127.0.0.1","port":5432,"database":"db","user":"u","password":"p"}},
			{"id":"same","name":"two","kind":"pg","config":{"host":"127.0.0.1","port":5432,"database":"db","user":"u","password":"p"}}
		]}`},
		{name: "duplicate name", content: `{"version":1,"datasources":[
			{"id":"one","name":"same","kind":"pg","config":{"host":"127.0.0.1","port":5432,"database":"db","user":"u","password":"p"}},
			{"id":"two","name":"same","kind":"pg","config":{"host":"127.0.0.1","port":5432,"database":"db","user":"u","password":"p"}}
		]}`},
		{name: "invalid record", content: `{"version":1,"datasources":[
			{"id":"one","name":"n","kind":"pg","config":{"host":"","port":5432,"database":"db","user":"u","password":"p"}}
		]}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "datasources.json")
			if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(path); err == nil {
				t.Fatal("expected load error")
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != test.content {
				t.Fatal("load failure rewrote the file")
			}
		})
	}
}

func TestStoreSaveFailureKeepsMemoryAndFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only directories")
	}
	directory := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(directory, "datasources.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(pgInput("first", "p")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directory, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(directory, 0o700)

	if _, err := store.Create(pgInput("second", "p")); err == nil {
		t.Fatal("expected save failure")
	}
	if len(store.List("")) != 1 {
		t.Fatal("memory changed after save failure")
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.List("")) != 1 {
		t.Fatal("file changed after save failure")
	}
}

func TestStoreConcurrentCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "datasources.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	var waitGroup sync.WaitGroup
	errorsChannel := make(chan error, 24)
	for index := 0; index < 24; index++ {
		waitGroup.Add(1)
		go func(position int) {
			defer waitGroup.Done()
			_, err := store.Create(pgInput(fmt.Sprintf("source-%d", position), "p"))
			if err != nil {
				errorsChannel <- err
			}
		}(index)
	}
	waitGroup.Wait()
	close(errorsChannel)
	for err := range errorsChannel {
		t.Fatal(err)
	}
	if len(store.List("")) != 24 {
		t.Fatalf("expected 24 items, got %d", len(store.List("")))
	}

	readErrors := make(chan error, 24)
	var readWaitGroup sync.WaitGroup
	for _, summary := range store.List("pg") {
		readWaitGroup.Add(1)
		go func(id string) {
			defer readWaitGroup.Done()
			if _, exists := store.Get(id); !exists {
				readErrors <- ErrNotFound
			}
			_ = store.List("pg")
		}(summary.ID)
	}
	readWaitGroup.Wait()
	close(readErrors)
	for err := range readErrors {
		t.Fatal(err)
	}

	conflictPath := filepath.Join(t.TempDir(), "conflict.json")
	conflictStore, err := Open(conflictPath)
	if err != nil {
		t.Fatal(err)
	}
	var conflictGroup sync.WaitGroup
	var conflictMutex sync.Mutex
	successCount := 0
	duplicateCount := 0
	for index := 0; index < 10; index++ {
		conflictGroup.Add(1)
		go func() {
			defer conflictGroup.Done()
			_, err := conflictStore.Create(pgInput("same", "p"))
			conflictMutex.Lock()
			defer conflictMutex.Unlock()
			if err == nil {
				successCount++
			} else if errors.Is(err, ErrDuplicateName) {
				duplicateCount++
			}
		}()
	}
	conflictGroup.Wait()
	if successCount != 1 || duplicateCount != 9 {
		t.Fatalf("unexpected conflict result: success=%d duplicate=%d", successCount, duplicateCount)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("PG2DM_DATASOURCES_FILE", "/tmp/custom-datasources.json")
	if got := DefaultPath(); got != "/tmp/custom-datasources.json" {
		t.Fatalf("unexpected env path: %q", got)
	}
	t.Setenv("PG2DM_DATASOURCES_FILE", "")
	if got := DefaultPath(); got != filepath.Join("config", "datasources.json") {
		t.Fatalf("unexpected default path: %q", got)
	}
}

func assertMode(t *testing.T, path string, expected os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != expected {
		t.Fatalf("%s mode = %o, want %o", path, info.Mode().Perm(), expected)
	}
}
