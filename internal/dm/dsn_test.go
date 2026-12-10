package dm

import (
	"database/sql"
	"database/sql/driver"
	"reflect"
	"strings"
	"testing"

	"pg2dm/internal/model"
)

func TestBuildDSNIsParsedByRealDriver(t *testing.T) {
	cfg := model.ConnectionConfig{
		Host:     "127.0.0.1",
		Port:     5236,
		User:     "dm_user",
		Password: "a@b:c?d&e=f%g/h#中文",
	}
	dsn, err := BuildDSN(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dsn, cfg.Password) {
		t.Fatalf("password must stay raw for dm driver: %s", dsn)
	}

	db, err := sql.Open("dm", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	driverContext, ok := db.Driver().(driver.DriverContext)
	if !ok {
		t.Fatal("dm driver does not implement DriverContext")
	}
	// OpenConnector 只解析 DSN，不建立网络连接，可直接验证真实驱动解析结果。
	connector, err := driverContext.OpenConnector(dsn)
	if err != nil {
		t.Fatal(err)
	}

	value := reflect.ValueOf(connector).Elem()
	if got := value.FieldByName("user").String(); got != cfg.User {
		t.Fatalf("user = %q, want %q", got, cfg.User)
	}
	if got := value.FieldByName("password").String(); got != cfg.Password {
		t.Fatalf("password = %q, want %q", got, cfg.Password)
	}
	if got := value.FieldByName("host").String(); got != cfg.Host {
		t.Fatalf("host = %q, want %q", got, cfg.Host)
	}
	if got := value.FieldByName("port").Int(); got != int64(cfg.Port) {
		t.Fatalf("port = %d, want %d", got, cfg.Port)
	}
	if got := value.FieldByName("connectTimeout").Int(); got != 5000 {
		t.Fatalf("connectTimeout = %d", got)
	}
	if got := value.FieldByName("socketTimeout").Int(); got != 600 {
		t.Fatalf("socketTimeout = %d", got)
	}
}

func TestBuildDSNRejectsUnsafeUserAndHost(t *testing.T) {
	cfg := model.ConnectionConfig{Host: "127.0.0.1", Port: 5236, User: "bad:name", Password: "p"}
	if _, err := BuildDSN(cfg); err == nil {
		t.Fatal("expected invalid username error")
	}
	cfg = model.ConnectionConfig{Host: "bad@host", Port: 5236, User: "u", Password: "p"}
	if _, err := BuildDSN(cfg); err == nil {
		t.Fatal("expected invalid host error")
	}
}
