package migrate

import (
	"strings"
	"testing"
)

func TestTargetTableName(t *testing.T) {
	if got := TargetTableName("orders", false); got != "orders" {
		t.Fatalf("unexpected unchanged name: %q", got)
	}
	if got := TargetTableName("orders", true); got != "ORDERS" {
		t.Fatalf("unexpected uppercase name: %q", got)
	}
}

func TestValidateTargetTableNames(t *testing.T) {
	if err := ValidateTargetTableNames([]string{"foo", "FOO"}, false); err != nil {
		t.Fatalf("conflict must be allowed when conversion is off: %v", err)
	}
	err := ValidateTargetTableNames([]string{"foo", "FOO"}, true)
	if err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected conflict error, got %v", err)
	}
	if err := ValidateTargetTableNames([]string{"foo", "bar"}, true); err != nil {
		t.Fatalf("unexpected conflict: %v", err)
	}
}
