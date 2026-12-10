package model

import "testing"

func validConfig() ConnectionConfig {
	return ConnectionConfig{Host: "127.0.0.1", Port: 5432, Database: "db", User: "u", Password: "p"}
}

func TestValidateConnection(t *testing.T) {
	if err := ValidateConnection(validConfig(), true); err != nil {
		t.Fatal(err)
	}
	cfg := validConfig()
	cfg.User = "u@example.com"
	if err := ValidateConnection(cfg, true); err != nil {
		t.Fatalf("PG user with @ must be accepted: %v", err)
	}
	cfg.Host = "::1"
	if err := ValidateConnection(cfg, true); err != nil {
		t.Fatalf("IPv6 host must be accepted: %v", err)
	}
	cfg.Host = "bad host@x"
	if err := ValidateConnection(cfg, true); err == nil {
		t.Fatal("expected invalid host error")
	}
	cfg = validConfig()
	cfg.Database = ""
	if err := ValidateConnection(cfg, true); err == nil {
		t.Fatal("expected missing database error")
	}
}

func TestValidateTablesRejectsEmptyAndDuplicate(t *testing.T) {
	if err := ValidateTables(nil); err == nil {
		t.Fatal("expected empty error")
	}
	if err := ValidateTables([]string{"a", "a"}); err == nil {
		t.Fatal("expected duplicate error")
	}
	if err := ValidateTables([]string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
}
