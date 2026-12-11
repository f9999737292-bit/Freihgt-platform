package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNLOPG001_RequiredMissingURLFailsBeforeBootstrap(t *testing.T) {
	embedded := false
	external := false
	err := bootstrapHarness("1", "  ", func() (string, func(), error) {
		embedded = true
		return "", nil, nil
	}, func(string, bool) error {
		external = true
		return nil
	})
	if embedded || external {
		t.Fatalf("bootstrap continued after missing URL embedded=%t external=%t", embedded, external)
	}
	if err == nil || !strings.Contains(err.Error(), "TEST_DATABASE_URL is required") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "no version found") || strings.Contains(err.Error(), "16.4.0") {
		t.Fatalf("required mode reached embedded catalog lookup: %v", err)
	}
}

func TestNLOPG002_MalformedURLFails(t *testing.T) {
	embedded := false
	err := bootstrapHarness("", "postgres://", func() (string, func(), error) {
		embedded = true
		return "", nil, nil
	}, func(string, bool) error {
		t.Fatal("external connect")
		return nil
	})
	if embedded {
		t.Fatal("malformed URL selected embedded PostgreSQL")
	}
	if err == nil {
		t.Fatal("expected malformed URL failure")
	}
}

func TestNLOPG003_InvalidRequiredModeFails(t *testing.T) {
	embedded := false
	err := bootstrapHarness("maybe", loopbackAdminURL, func() (string, func(), error) {
		embedded = true
		return "", nil, nil
	}, func(string, bool) error {
		t.Fatal("external connect")
		return nil
	})
	if embedded {
		t.Fatal("invalid required mode selected embedded PostgreSQL")
	}
	if err == nil || !strings.Contains(err.Error(), "invalid REQUIRE_TEST_DATABASE") {
		t.Fatalf("got %v", err)
	}
}

func TestNLOPG004_ExplicitExternalURLSelectsExternalPath(t *testing.T) {
	embedded := false
	var gotExternal bool
	err := bootstrapHarness("", loopbackAdminURL, func() (string, func(), error) {
		embedded = true
		return "", nil, fmtEmbedded()
	}, func(_ string, external bool) error {
		gotExternal = external
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if embedded || !gotExternal {
		t.Fatalf("embedded=%t external=%t", embedded, gotExternal)
	}
}

func TestNLOPG005_ExternalFailureDoesNotStartEmbedded(t *testing.T) {
	embedded := false
	err := bootstrapHarness("1", loopbackAdminURL, func() (string, func(), error) {
		embedded = true
		return "", nil, fmtEmbedded()
	}, func(string, bool) error {
		return errExternalConnect
	})
	if embedded {
		t.Fatal("external failure fell back to embedded PostgreSQL")
	}
	if err == nil || !strings.Contains(err.Error(), "dial refused") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "16.4.0") {
		t.Fatalf("catalog lookup: %v", err)
	}
}

func TestNLOPG006_UnsafeDatabaseTargetFails(t *testing.T) {
	cases := []string{
		"postgres://rfx_test:pw@db.staging.example.com:5432/freight_test?sslmode=disable",
		"postgres://nlo10d:pw@127.0.0.1:5432/postgres?sslmode=disable",
		"postgres://rfx_test:pw@127.0.0.1:5432/nlo10d_0123abcd?sslmode=disable",
		"postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=require",
		"postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable&host=evil.example",
		"postgres://rfx_test:pw@127.0.0.1,evil.example:5432/freight_test?sslmode=disable",
		"host=/tmp port=5432 dbname=freight_test user=rfx_test password=pw sslmode=disable",
	}
	for i, raw := range cases {
		t.Run(fmt.Sprintf("case_%d", i+1), func(t *testing.T) {
			embedded := false
			err := bootstrapHarness("1", raw, func() (string, func(), error) {
				embedded = true
				return "", nil, nil
			}, func(string, bool) error {
				t.Fatal("unsafe target reached connect")
				return nil
			})
			if embedded {
				t.Fatal("unsafe target selected embedded PostgreSQL")
			}
			if err == nil {
				t.Fatal("expected rejection")
			}
			if strings.Contains(err.Error(), "pw") && strings.Contains(raw, ":pw@") {
				t.Fatalf("credential leaked: %v", err)
			}
		})
	}
	if _, err := parseAndValidateExternalAdminURL("host=127.0.0.1 port=5432 dbname=freight_test user=rfx_test password=pw sslmode=disable"); err != nil {
		t.Fatalf("keyword loopback URL rejected: %v", err)
	}
}

func TestNLOPG007_CreateFailureDoesNotAuthorizeCleanup(t *testing.T) {
	const name = "nlo10d_0123abcd"
	if err := rejectPreexistingDatabase(true, name); err == nil {
		t.Fatal("pre-existing database was adoptable")
	}
	stmt, err := ownedCleanupStatement(false, name)
	if err == nil || stmt != "" {
		t.Fatalf("cleanup authorized without creation: %q %v", stmt, err)
	}
	if _, err := ownedCleanupStatement(false, "postgres"); err == nil {
		t.Fatal("cleanup of postgres was authorized")
	}
}

func TestNLOPG008_CleanupTargetsOnlyOwnedDatabase(t *testing.T) {
	const name = "nlo10d_0123abcd"
	stmt, err := ownedCleanupStatement(true, name)
	if err != nil {
		t.Fatal(err)
	}
	if stmt != `DROP DATABASE IF EXISTS "nlo10d_0123abcd" WITH (FORCE)` {
		t.Fatalf("statement = %s", stmt)
	}
	for _, foreign := range []string{"postgres", "freight_test", "freight_nlo_ci_0123abcd0123abcd", "nlo10d_0123abcd;drop", "nlo10d_0123ABC", "nlo10d_", "other_0123abcd"} {
		if _, err := ownedCleanupStatement(true, foreign); err == nil {
			t.Fatalf("cleanup accepted %s", foreign)
		}
	}
}

func TestNLOPG009_CredentialsAreRedacted(t *testing.T) {
	const secret = "UniqueSecret99"
	msg := redactSecrets("postgres://rfx_test:" + secret + "@127.0.0.1:5432/freight_test password=" + secret)
	if strings.Contains(msg, secret) {
		t.Fatalf("leaked: %s", msg)
	}
	if !strings.Contains(msg, "rfx_test:***") || !strings.Contains(msg, "password=***") {
		t.Fatalf("redaction shape: %s", msg)
	}
	err := redactErr(os.ErrInvalid)
	if err != os.ErrInvalid {
		t.Fatalf("plain error changed: %v", err)
	}
}

func TestNLOPG_UnconfiguredSelectionUsesEmbeddedCallbackOnly(t *testing.T) {
	embedded := false
	stopped := false
	err := bootstrapHarness("", "", func() (string, func(), error) {
		embedded = true
		return "postgres://nlo10d:nlo10d@127.0.0.1:1/postgres?sslmode=disable", func() { stopped = true }, nil
	}, func(_ string, external bool) error {
		if external {
			t.Fatal("unconfigured selection used external mode")
		}
		return errExternalConnect
	})
	if !embedded || !stopped {
		t.Fatalf("embedded=%t stopped=%t", embedded, stopped)
	}
	if err == nil || !strings.Contains(err.Error(), "dial refused") {
		t.Fatalf("got %v", err)
	}
}

func TestLookupMigrationsPreserveOrderAndFiles(t *testing.T) {
	want := []string{
		"000026_add_shipment_telemetry_foundation_v0.7.0.up.sql",
		"000027_add_shipment_eta_intelligence_v0.7.1.up.sql",
	}
	if len(lookupMigrationFiles) != len(want) {
		t.Fatalf("migrations = %v", lookupMigrationFiles)
	}
	for i := range want {
		if lookupMigrationFiles[i] != want[i] {
			t.Fatalf("migration[%d] = %s", i, lookupMigrationFiles[i])
		}
		path := filepath.Join("..", "..", "..", "..", "infrastructure", "migrations", want[i])
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCleanupDiagnosticOnlyAfterSuccessfulDrop(t *testing.T) {
	var buf bytes.Buffer
	if err := reportOwnedCleanupResult(&buf, nil); err != nil {
		t.Fatal(err)
	}
	if buf.String() != ownedDatabaseCleanupSuccess+"\n" {
		t.Fatalf("diagnostic = %q", buf.String())
	}
	if strings.Contains(buf.String(), "postgres://") || strings.Contains(buf.String(), "password=") {
		t.Fatalf("diagnostic exposed connection data: %q", buf.String())
	}
	buf.Reset()
	err := reportOwnedCleanupResult(&buf, fmt.Errorf("DROP DATABASE nlo10d_0123abcd failed"))
	if err == nil {
		t.Fatal("failed DROP was reported as success")
	}
	if buf.Len() != 0 {
		t.Fatalf("failed DROP emitted %q", buf.String())
	}
	buf.Reset()
	if err := reportOwnedCleanupResult(nil, nil); err == nil {
		t.Fatal("missing writer reported success")
	}
	if strings.Contains(buf.String(), ownedDatabaseCleanupSuccess) {
		t.Fatal("diagnostic emitted without a writer")
	}
}

func TestCleanupDiagnosticIsNotOnStdoutProtocol(t *testing.T) {
	body, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "reportOwnedCleanupResult(os.Stderr, nil)") {
		t.Fatal("cleanup success is not written to stderr")
	}
	if strings.Contains(text, "fmt.Println(ownedDatabaseCleanupSuccess)") || strings.Contains(text, `fmt.Printf("%s\n", ownedDatabaseCleanupSuccess)`) {
		t.Fatal("cleanup diagnostic uses the harness stdout protocol")
	}
}

func TestOwnedDatabaseNameShape(t *testing.T) {
	name, err := newOwnedDatabaseName()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateOwnedDatabaseName(name); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "nlo10d_") || len(name) != len("nlo10d_")+8 {
		t.Fatalf("name = %s", name)
	}
}

const loopbackAdminURL = "postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable"

var errExternalConnect = externalConnectError{}

type externalConnectError struct{}

func (externalConnectError) Error() string { return "connect admin database: dial refused" }

func fmtEmbedded() error { return externalConnectError{} }
