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
	assertNoEmbeddedDownload(t, msg)
	assertNoCredentials(t, msg)
}

func TestCIPG003_RequiredModeUnreachableDBFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:rfx_test@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected fail-closed error for unreachable external database")
	}
	msg := formatErrorWithoutSecrets(err)
	assertNoEmbeddedDownload(t, msg)
	assertNoCredentials(t, msg)
}

func TestCIPG004_ExternalFailureDoesNotTriggerEmbeddedDownload(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:rfx_test@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected external failure")
	}
	assertNoEmbeddedDownload(t, formatErrorWithoutSecrets(err))
}

func TestCIPG012_UnsafeDatabaseTargetRejected(t *testing.T) {
	cases := []struct {
		name string
		url  string
	}{
		{name: "remote_host", url: "postgres://rfx_test:secret@db.staging.example.com:5432/freight_test?sslmode=disable"},
		{name: "production_db_name", url: "postgres://rfx_test:secret@127.0.0.1:5432/freight_platform?sslmode=disable"},
		{name: "prod_user", url: "postgres://freight_prod:secret@127.0.0.1:5432/freight_test?sslmode=disable"},
		{name: "rds_host", url: "postgres://rfx_test:secret@myapp.abc123.rds.amazonaws.com:5432/freight_test?sslmode=disable"},
		{name: "host_query_override", url: "postgres://rfx_test:secret@127.0.0.1:5432/freight_test?sslmode=disable&host=evil.example"},
		{name: "missing_sslmode", url: "postgres://rfx_test:secret@127.0.0.1:5432/freight_test"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseAndValidateTestDatabaseURL(tc.url)
			if err == nil {
				t.Fatal("expected rejection")
			}
			msg := formatErrorWithoutSecrets(err)
			if !strings.Contains(msg, "unsafe TEST_DATABASE_URL") && !strings.Contains(msg, "rejected") && !strings.Contains(msg, "required") {
				t.Fatalf("expected unsafe rejection, got %s", msg)
			}
			assertNoCredentials(t, msg)
		})
	}
}

func TestCIPG011_CredentialRedaction(t *testing.T) {
	msg := redactSecrets("dial failed postgres://rfx_test:Super%21Secret@127.0.0.1:5432/freight_test and password=Super%21Secret")
	if strings.Contains(msg, "Super") || strings.Contains(msg, "Secret") {
		t.Fatalf("password not redacted: %s", msg)
	}
	if !strings.Contains(msg, "***") {
		t.Fatalf("expected redaction marker: %s", msg)
	}
}

func TestCIPG005_LocalEmbeddedFallbackModeSelected(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "")
	if requireTestDatabaseEnabled() {
		t.Fatal("REQUIRE_TEST_DATABASE unexpectedly enabled")
	}
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) != "" {
		t.Fatal("TEST_DATABASE_URL must be empty for mode C selection assertion")
	}
}

func TestR4_002_EmbeddedBootstrapCatalogAccepted(t *testing.T) {
	dsn := "postgres://freight:freight@127.0.0.1:5432/freight_test?sslmode=disable"
	if _, err := parseAndValidateTestDatabaseURL(dsn); err != nil {
		t.Fatalf("Mode C bootstrap catalog freight_test must be accepted: %v", err)
	}
	rejected := "postgres://freight:freight@127.0.0.1:5432/freight_ct_test?sslmode=disable"
	if _, err := parseAndValidateTestDatabaseURL(rejected); err == nil {
		t.Fatal("legacy freight_ct_test catalog must remain rejected by admin allowlist")
	}
}

func TestR4_003_MainStartExecutionPostgresModeC(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "")
	pool := startExecutionPostgres(t)
	if pool == nil {
		t.Fatal("expected Mode C pool from startExecutionPostgres")
	}
	var db string
	if err := pool.QueryRow(context.Background(), "select current_database()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	if db != "freight_test" {
		t.Fatalf("Mode C connected database=%q want freight_test", db)
	}
}

func TestInvalidRequiredModeFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "maybe")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:rfx_test@127.0.0.1:5432/freight_test?sslmode=disable")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected invalid REQUIRE_TEST_DATABASE to fail closed")
	}
	if !strings.Contains(err.Error(), "invalid REQUIRE_TEST_DATABASE") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCIPGSafeLoopbackAccepted(t *testing.T) {
	for _, raw := range []string{
		"postgres://rfx_test:rfx_test@localhost:5432/freight_test?sslmode=disable",
		"postgres://rfx_test:rfx_test@127.0.0.1:5432/freight_test?sslmode=disable",
	} {
		if _, err := parseAndValidateTestDatabaseURL(raw); err != nil {
			t.Fatalf("loopback URL rejected: %v", err)
		}
	}
}

func TestOwnedDatabasePrefixAndCleanupScope(t *testing.T) {
	if !strings.HasPrefix(ownedDBPrefix, "freight_ct_exec_") {
		t.Fatalf("owned DB prefix drifted: %s", ownedDBPrefix)
	}
}

func assertNoEmbeddedDownload(t *testing.T, msg string) {
	t.Helper()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "no version found") || strings.Contains(msg, "embedded-postgres-binaries") || strings.Contains(lower, "start embedded") {
		t.Fatalf("must not attempt embedded download: %s", msg)
	}
}

func assertNoCredentials(t *testing.T, msg string) {
	t.Helper()
	if strings.Contains(msg, "rfx_test:rfx_test") || strings.Contains(msg, "secret") || strings.Contains(msg, "Super") {
		t.Fatalf("credentials leaked: %s", msg)
	}
}
