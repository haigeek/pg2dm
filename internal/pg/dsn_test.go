package pg

import (
	"net/url"
	"testing"

	"pg2dm/internal/model"
)

func TestBuildDSNRoundTripsSpecialCharacters(t *testing.T) {
	cfg := model.ConnectionConfig{
		Host:     "127.0.0.1",
		Port:     5432,
		Database: "my db",
		User:     "u@example.com",
		Password: "p@ss:/?#&=% 中文",
	}
	parsed, err := url.Parse(BuildDSN(cfg))
	if err != nil {
		t.Fatal(err)
	}
	password, ok := parsed.User.Password()
	if !ok || password != cfg.Password {
		t.Fatalf("password mismatch: %q", password)
	}
	if parsed.User.Username() != cfg.User {
		t.Fatalf("user mismatch: %q", parsed.User.Username())
	}
	if parsed.Path != "/my db" {
		t.Fatalf("database mismatch: %q", parsed.Path)
	}
	if got := parsed.Query().Get("options"); got != "-c DateStyle=ISO -c extra_float_digits=3" {
		t.Fatalf("session options missing: %q", got)
	}
	if got := parsed.Query().Get("connect_timeout"); got != "8" {
		t.Fatalf("connect timeout mismatch: %q", got)
	}
}
