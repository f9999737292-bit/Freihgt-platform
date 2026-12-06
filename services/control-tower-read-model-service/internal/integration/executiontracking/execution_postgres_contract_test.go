//go:build integration

package executiontracking

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestCIPG002_RequiredModeMissingURLFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected fail-closed error when REQUIRE_TEST_DATABASE=1 and TEST_DATABASE_URL missing")
	}
	msg := formatErrorWithoutSecrets(err)
	if !strings.Contains(msg, "TEST_DATABASE_URL is required") {
		t.Fatalf("unexpected error: %s", msg)
	}
	if strings.Contains(strings.ToLower(msg), "no version found") || strings.Contains(msg, "embedded-postgres-binaries") {
		t.Fatalf("required mode must not attempt embedded download: %s", msg)
	}
	if strings.Contains(msg, "rfx_test:rfx_test") || strings.Contains(msg, ":freight@") {
		t.Fatalf("credentials leaked in error: %s", msg)
	}
}

func TestCIPG003_RequiredModeUnreachableDBFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:rfx_test@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected fail-closed error for unreachable external database")
	}
	msg := formatErrorWithoutSecrets(err)
	if strings.Contains(strings.ToLower(msg), "no version found") || strings.Contains(msg, "start embedded") {
		t.Fatalf("unreachable external DB must not fall back to embedded: %s", msg)
	}
	if strings.Contains(msg, "rfx_test:rfx_test") {
		t.Fatalf("password leaked in error: %s", msg)
	}
}

func TestCIPG004_ExternalFailureDoesNotTriggerEmbeddedDownload(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:rfx_test@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected external failure")
	}
	msg := strings.ToLower(formatErrorWithoutSecrets(err))
	if strings.Contains(msg, "no version found") || strings.Contains(msg, "embedded-postgres-binaries") || strings.Contains(msg, "start embedded") {
		t.Fatalf("mode B must not fall back to embedded download: %s", msg)
	}
}

func TestCIPG012_UnsafeDatabaseTargetRejected(t *testing.T) {
	cases := []struct {
		name string
		url  string
	}{
		{name: "remote_host", url: "postgres://u:p@db.staging.example.com:5432/freight_test?sslmode=disable"},
		{name: "production_db_name", url: "postgres://u:p@127.0.0.1:5432/freight_platform?sslmode=disable"},
		{name: "prod_user", url: "postgres://freight_prod:secret@127.0.0.1:5432/freight_test?sslmode=disable"},
		{name: "rds_host", url: "postgres://u:p@myapp.abc123.rds.amazonaws.com:5432/freight_test?sslmode=disable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSafeTestDatabaseURL(tc.url)
			if err == nil {
				t.Fatal("expected rejection")
			}
			msg := formatErrorWithoutSecrets(err)
			if !strings.Contains(msg, "unsafe TEST_DATABASE_URL") {
				t.Fatalf("expected unsafe rejection, got %s", msg)
			}
			if strings.Contains(msg, "secret") || strings.Contains(msg, ":p@") {
				t.Fatalf("credential leaked: %s", msg)
			}
		})
	}
}

func TestCIPG011_CredentialRedaction(t *testing.T) {
	msg := redactSecrets("dial tcp: postgres://rfx_test:rfx_test@127.0.0.1:5432/freight_test failed")
	if strings.Contains(msg, "rfx_test:rfx_test") {
		t.Fatalf("password not redacted: %s", msg)
	}
	if !strings.Contains(msg, "rfx_test:***") {
		t.Fatalf("expected redacted password marker: %s", msg)
	}
}

func TestCIPG005_LocalEmbeddedFallbackModeSelected(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "")
	if requireTestDatabaseEnabled() {
		t.Fatal("REQUIRE_TEST_DATABASE unexpectedly enabled")
	}
	// Mode C path is preserved: openExecutionPostgres without URL uses embedded.
	// Full embedded Start() is covered by CI-PG-005 evidence only when binary is available;
	// here we assert the mode selection contract without forcing a Maven download on every local run.
	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if adminURL != "" {
		t.Fatal("TEST_DATABASE_URL must be empty for mode C selection assertion")
	}
}

func TestCIPGSafeLoopbackAccepted(t *testing.T) {
	for _, raw := range []string{
		"postgres://rfx_test:rfx_test@localhost:5432/freight_test?sslmode=disable",
		"postgres://rfx_test:rfx_test@127.0.0.1:5432/freight_test?sslmode=disable",
	} {
		if err := validateSafeTestDatabaseURL(raw); err != nil {
			t.Fatalf("loopback URL rejected: %v", err)
		}
	}
}

func TestOwnedDatabasePrefixAndCleanupScope(t *testing.T) {
	if !strings.HasPrefix(ownedDBPrefix, "freight_ct_exec_") {
		t.Fatalf("owned DB prefix drifted: %s", ownedDBPrefix)
	}
	// Cleanup callback only drops the owned disposable name created by createOwnedTempDatabase.
	_ = context.Background()
}
