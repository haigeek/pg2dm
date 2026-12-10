package secret

import (
	"strings"
	"testing"

	"pg2dm/internal/model"
)

func TestSanitizeRemovesPasswordAndURLs(t *testing.T) {
	cfg := model.ConnectionConfig{Password: "p@ss-中文"}
	message := "postgres://u:p%40ss@127.0.0.1/db?password=p@ss-中文&pwd=other"
	got := Sanitize(message, cfg)
	for _, secret := range []string{"p@ss-中文", "p%40ss", "password=", "pwd=other"} {
		if strings.Contains(got, secret) {
			t.Fatalf("secret %q leaked in %q", secret, got)
		}
	}
	if !strings.Contains(got, "postgres://***") {
		t.Fatalf("url not redacted: %q", got)
	}
}

func TestSanitizeUsernameFormats(t *testing.T) {
	cfg := model.ConnectionConfig{User: "test_user"}
	message := "failed to connect to `user=test_user database=missing`: " +
		"password authentication failed for user \"test_user\"; " +
		"username='test_user', role test_user"
	got := Sanitize(message, cfg)
	if strings.Contains(got, "test_user") {
		t.Fatalf("username leaked: %q", got)
	}
	for _, expected := range []string{"user=***", "user ***", "username=***", "role ***"} {
		if !strings.Contains(got, expected) {
			t.Fatalf("expected %q in %q", expected, got)
		}
	}
}

func TestSanitizeDoesNotReplaceSingleCharacterUsernameEverywhere(t *testing.T) {
	cfg := model.ConnectionConfig{User: "a"}
	message := "a normal sentence with a database; user=a and user=alice"
	got := Sanitize(message, cfg)
	if !strings.Contains(got, "a normal sentence with a database") {
		t.Fatalf("ordinary text was over-redacted: %q", got)
	}
	if !strings.Contains(got, "user=***") {
		t.Fatalf("configured username was not redacted: %q", got)
	}
	if !strings.Contains(got, "user=alice") {
		t.Fatalf("different username should remain: %q", got)
	}
}
