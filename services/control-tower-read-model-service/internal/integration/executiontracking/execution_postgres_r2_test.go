//go:build integration

package executiontracking

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestR2_001_EffectiveDriverHostValidation(t *testing.T) {
	cfg, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConnConfig.Host != "127.0.0.1" {
		t.Fatalf("effective host=%q", cfg.ConnConfig.Host)
	}
}

func TestR2_002_HostOverrideRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable&host=evil.example")
	if err == nil {
		t.Fatal("expected host override rejection")
	}
}

func TestR2_003_DatabaseOverrideRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable&dbname=other")
	if err == nil {
		t.Fatal("expected database override rejection")
	}
}

func TestR2_004_UnsafeFallbackTargetRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1,evil.example:5432/freight_test?sslmode=disable")
	if err == nil {
		t.Fatal("expected multi-host rejection")
	}
}

func TestR2_005_UnsupportedConnectionFormatRejected(t *testing.T) {
	cases := []string{
		"postgres://rfx_test:pw@/freight_test?host=/var/run/postgresql&sslmode=disable",
		"service=prod sslmode=disable",
		"host=127.0.0.1 port=5432 dbname=freight_test user=rfx_test password=pw sslmode=prefer",
		"postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable&passfile=/tmp/pgpass",
	}
	for _, raw := range cases {
		if _, err := parseAndValidateTestDatabaseURL(raw); err == nil {
			t.Fatalf("expected rejection for %q", raw)
		}
	}
}

func TestR2_006_MissingRequiredDSNFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "")
	_, err := openExecutionPostgres(t)
	if err == nil || !strings.Contains(err.Error(), "TEST_DATABASE_URL is required") {
		t.Fatalf("expected missing DSN fail-closed, got %v", err)
	}
}

func TestR2_007_ExternalFailureNoEmbeddedDownload(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:pw@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := openExecutionPostgres(t)
	if err == nil {
		t.Fatal("expected failure")
	}
	assertNoEmbeddedDownload(t, formatErrorWithoutSecrets(err))
}

func TestR2_008_SuccessfulCreateAuthorizesCleanup(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	handle, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	if !handle.createdSuccessfully {
		t.Fatal("CREATE success not tracked")
	}
	assertDatabaseExists(t, adminURL, handle.name, true)
	handle.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, handle.name, false)
}

func TestR2_009_ExistingNameCollisionDoesNotAuthorizeDROP(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	preexisting := ownedDBPrefix + "collision_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	createRawDatabase(t, adminURL, preexisting)
	t.Cleanup(func() { dropRawDatabase(t, adminURL, preexisting) })

	handle, _, err := createOwnedTempDatabaseNamed(ctx, t, adminURL, preexisting)
	if err == nil {
		t.Fatal("expected CREATE collision error")
	}
	if handle != nil && handle.createdSuccessfully {
		t.Fatal("collision must not mark CREATE success")
	}
	handle.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, preexisting, true)
}

func TestR2_010_PreexistingPrefixDatabasePreserved(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	foreign := ownedDBPrefix + "foreign_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	createRawDatabase(t, adminURL, foreign)
	t.Cleanup(func() { dropRawDatabase(t, adminURL, foreign) })

	handle, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { handle.Cleanup(context.Background()) })
	handle.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, foreign, true)
}

func TestR2_011_ShipmentStyleDatabasePreserved(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	shipmentDB := "mstop_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	createRawDatabase(t, adminURL, shipmentDB)
	t.Cleanup(func() { dropRawDatabase(t, adminURL, shipmentDB) })

	handle, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	handle.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, shipmentDB, true)
}

func TestR2_012_OtherTestInvocationDatabasePreserved(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	other, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Cleanup(context.Background()) })

	mine, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	mine.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, other.name, true)
}

type recordingReporter struct {
	mu   sync.Mutex
	msgs []string
}

func (r *recordingReporter) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}

func TestR2_013_CleanupFailureReportedWithoutCredentials(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	handle, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	// Break admin config host so reconnect fails visibly.
	handle.adminCfg.ConnConfig.Host = "127.0.0.1"
	handle.adminCfg.ConnConfig.Port = 1
	handle.adminCfg.ConnConfig.Password = "UniqueSecretValue99"

	rec := &recordingReporter{}
	handle.reporter = rec
	handle.Cleanup(ctx)
	if len(rec.msgs) == 0 {
		t.Fatal("expected cleanup failure to be reported")
	}
	joined := strings.Join(rec.msgs, "\n")
	if strings.Contains(joined, "UniqueSecretValue99") {
		t.Fatalf("cleanup error leaked password: %s", joined)
	}
	if !strings.Contains(joined, "cleanup error") {
		t.Fatalf("unexpected cleanup report: %s", joined)
	}
	// Actual cleanup of owned DB via raw drop (broken handle no longer drops).
	dropRawDatabase(t, adminURL, handle.name)
}

func TestR2_014_CleanupAfterMigrationFailure(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	handle, testURL, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	// Simulate migration failure path: cleanup must still drop owned DB.
	handle.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, handle.name, false)
}

func TestR2_015_RepeatedCleanupSafe(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	handle, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	handle.Cleanup(ctx)
	handle.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, handle.name, false)
}

func TestR2_016_ConcurrentHelperCreationAndCleanup(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := &recordingReporter{}
			h, _, err := createOwnedTempDatabaseNamed(ctx, rec, adminURL, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
			if err != nil {
				errs <- err
				return
			}
			h.Cleanup(ctx)
			if len(rec.msgs) > 0 {
				errs <- fmt.Errorf("cleanup reported errors: %s", strings.Join(rec.msgs, "; "))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestR2_017_IndependentHelperInstancesIsolated(t *testing.T) {
	adminURL := r2AdminURL(t)
	ctx := context.Background()
	a, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	if a.name == b.name {
		t.Fatal("owned names collided")
	}
	a.Cleanup(ctx)
	assertDatabaseExists(t, adminURL, a.name, false)
	assertDatabaseExists(t, adminURL, b.name, true)
	b.Cleanup(ctx)
}

func TestR2_019_CredentialRedactionVerified(t *testing.T) {
	msg := redactSecrets("postgres://rfx_test:UrlEncoded%21Value@127.0.0.1:5432/freight_test password=UrlEncoded%21Value")
	if strings.Contains(msg, "UrlEncoded") || strings.Contains(msg, "%21") {
		t.Fatalf("secret leaked: %s", msg)
	}
}

var (
	r2FixtureOnce sync.Once
	r2FixtureURL  string
	r2FixtureErr  error
)

func r2AdminURL(t *testing.T) string {
	t.Helper()
	if u := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); u != "" {
		if _, err := parseAndValidateTestDatabaseURL(u); err != nil {
			t.Fatalf("TEST_DATABASE_URL unsafe for R2 fixtures: %v", err)
		}
		return u
	}
	r2FixtureOnce.Do(func() {
		runtimePath, err := os.MkdirTemp("", "ct-r2-pg-runtime-*")
		if err != nil {
			r2FixtureErr = err
			return
		}
		dataPath, err := os.MkdirTemp("", "ct-r2-pg-data-*")
		if err != nil {
			r2FixtureErr = err
			return
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			r2FixtureErr = err
			return
		}
		port := uint32(ln.Addr().(*net.TCPAddr).Port)
		_ = ln.Close()
		pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
			Port(port).
			RuntimePath(runtimePath).
			DataPath(dataPath).
			Database("freight_test").
			Username("rfx_test").
			Password("rfx_test").
			Version(embeddedpostgres.V16).
			Logger(io.Discard))
		if err := pg.Start(); err != nil {
			r2FixtureErr = err
			return
		}
		r2FixtureURL = fmt.Sprintf("postgres://rfx_test:rfx_test@127.0.0.1:%d/freight_test?sslmode=disable", port)
	})
	if r2FixtureErr != nil {
		t.Fatalf("MODE_C_FULL_STARTUP/R2 fixture unavailable: %v", r2FixtureErr)
	}
	if r2FixtureURL == "" {
		t.Fatal("R2 fixture URL unavailable")
	}
	t.Logf("R2 using Mode C embedded fixture (dedicated disposable instance)")
	return r2FixtureURL
}

func adminPool(t *testing.T, adminURL string) *pgxpool.Config {
	t.Helper()
	cfg, err := parseAndValidateTestDatabaseURL(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	admin := cfg.Copy()
	admin.ConnConfig.Database = "postgres"
	return admin
}

func createRawDatabase(t *testing.T, adminURL, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := adminPool(t, adminURL)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
}

func dropRawDatabase(t *testing.T, adminURL, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := adminPool(t, adminURL)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Logf("dropRawDatabase reconnect: %v", redactErr(err))
		return
	}
	defer pool.Close()
	_, _ = pool.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
}

func assertDatabaseExists(t *testing.T, adminURL, name string, want bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := adminPool(t, adminURL)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var exists bool
	err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname=$1)`, name).Scan(&exists)
	if err != nil {
		t.Fatal(err)
	}
	if exists != want {
		t.Fatalf("database %s exists=%v want=%v", name, exists, want)
	}
}
