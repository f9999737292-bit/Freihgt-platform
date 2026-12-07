//go:build integration

package testpg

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

func TestNLOCI002_MissingRequiredDSNFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "")
	_, err := open(t, context.Background())
	if err == nil || !strings.Contains(err.Error(), "TEST_DATABASE_URL is required") {
		t.Fatalf("expected fail-closed, got %v", err)
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "start embedded") || strings.Contains(msg, "embedded-postgres-binaries") || strings.Contains(msg, "no version found") {
		t.Fatalf("required mode attempted embedded: %v", err)
	}
}

func TestNLOCI003_UnreachableFailClosed(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "1")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:pw@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := open(t, context.Background())
	if err == nil {
		t.Fatal("expected unreachable failure")
	}
	msg := strings.ToLower(redactSecrets(err.Error()))
	if strings.Contains(msg, "start embedded") || strings.Contains(msg, "embedded-postgres-binaries") || strings.Contains(msg, "no version found") {
		t.Fatalf("embedded fallback: %s", msg)
	}
}

func TestNLOCI004_ModeBNoEmbeddedFallback(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:pw@127.0.0.1:1/freight_test?sslmode=disable")
	_, err := open(t, context.Background())
	if err == nil || strings.Contains(strings.ToLower(err.Error()), "start embedded") {
		t.Fatalf("mode B fallback: %v", err)
	}
}

func TestNLOCI005_UnsafeHostRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:secret@db.staging.example.com:5432/freight_test?sslmode=disable")
	if err == nil {
		t.Fatal("expected rejection")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("credential leaked: %v", err)
	}
}

func TestNLOCI006_HostOverrideRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable&host=evil.example")
	if err == nil {
		t.Fatal("expected host override rejection")
	}
}

func TestNLOCI007_DatabaseOverrideRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable&dbname=other")
	if err == nil {
		t.Fatal("expected database override rejection")
	}
}

func TestNLOCI008_UnsafeFallbackRejected(t *testing.T) {
	_, err := parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@127.0.0.1,evil.example:5432/freight_test?sslmode=disable")
	if err == nil {
		t.Fatal("expected multi-host rejection")
	}
	_, err = parseAndValidateTestDatabaseURL("postgres://rfx_test:pw@/freight_test?host=/tmp&sslmode=disable")
	if err == nil {
		t.Fatal("expected unix socket rejection")
	}
}

func TestNLOCI009_InvalidRequireRejected(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "maybe")
	t.Setenv("TEST_DATABASE_URL", "postgres://rfx_test:pw@127.0.0.1:5432/freight_test?sslmode=disable")
	_, err := open(t, context.Background())
	if err == nil || !strings.Contains(err.Error(), "invalid REQUIRE_TEST_DATABASE") {
		t.Fatalf("got %v", err)
	}
}

func TestNLOCI014_Redaction(t *testing.T) {
	msg := redactSecrets("postgres://rfx_test:UniqueSecret99@127.0.0.1:5432/freight_test password=UniqueSecret99")
	if strings.Contains(msg, "UniqueSecret99") {
		t.Fatalf("leaked: %s", msg)
	}
}

func TestNLOCI010_CreateAndCleanup(t *testing.T) {
	admin := nloFixtureURL(t)
	ctx := context.Background()
	h, _, err := createOwnedTempDatabase(ctx, t, admin, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	if err != nil {
		t.Fatal(err)
	}
	if !h.createdSuccessfully {
		t.Fatal("create not tracked")
	}
	assertDB(t, admin, h.name, true)
	h.Cleanup(ctx)
	assertDB(t, admin, h.name, false)
}

func TestNLOCI011_CollisionDoesNotDrop(t *testing.T) {
	admin := nloFixtureURL(t)
	ctx := context.Background()
	name := ownedDBPrefix + "collision" + strings.ReplaceAll(uuid.NewString(), "-", "")[:6]
	createRaw(t, admin, name)
	t.Cleanup(func() { dropRaw(t, admin, name) })
	h, _, err := createOwnedTempDatabase(ctx, t, admin, name)
	if err == nil || (h != nil && h.createdSuccessfully) {
		t.Fatal("collision must not authorize ownership")
	}
	if h != nil {
		h.Cleanup(ctx)
	}
	assertDB(t, admin, name, true)
}

func TestNLOCI012_PreexistingPreserved(t *testing.T) {
	admin := nloFixtureURL(t)
	ctx := context.Background()
	foreign := ownedDBPrefix + "foreign" + strings.ReplaceAll(uuid.NewString(), "-", "")[:6]
	createRaw(t, admin, foreign)
	t.Cleanup(func() { dropRaw(t, admin, foreign) })
	h, _, err := createOwnedTempDatabase(ctx, t, admin, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	if err != nil {
		t.Fatal(err)
	}
	h.Cleanup(ctx)
	assertDB(t, admin, foreign, true)
}

func TestNLOCI013_OtherInvocationPreserved(t *testing.T) {
	admin := nloFixtureURL(t)
	ctx := context.Background()
	a, _, err := createOwnedTempDatabase(ctx, t, admin, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Cleanup(context.Background()) })
	b, _, err := createOwnedTempDatabase(ctx, t, admin, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	if err != nil {
		t.Fatal(err)
	}
	b.Cleanup(ctx)
	assertDB(t, admin, a.name, true)
}

func TestNLOCI014_CleanupFailureVisible(t *testing.T) {
	admin := nloFixtureURL(t)
	ctx := context.Background()
	h, _, err := createOwnedTempDatabase(ctx, t, admin, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	if err != nil {
		t.Fatal(err)
	}
	h.adminCfg.ConnConfig.Port = 1
	h.adminCfg.ConnConfig.Password = "UniqueSecret99"
	rec := &recordingReporter{}
	h.reporter = rec
	h.Cleanup(ctx)
	joined := strings.Join(rec.msgs, "\n")
	if !strings.Contains(joined, "cleanup error") || strings.Contains(joined, "UniqueSecret99") {
		t.Fatalf("cleanup report: %s", joined)
	}
	dropRaw(t, admin, h.name)
}

func TestNLOCI015_ConcurrentIsolation(t *testing.T) {
	admin := nloFixtureURL(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := &recordingReporter{}
			h, _, err := createOwnedTempDatabase(ctx, rec, admin, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
			if err != nil {
				errs <- err
				return
			}
			h.Cleanup(ctx)
			if len(rec.msgs) > 0 {
				errs <- fmt.Errorf("%s", strings.Join(rec.msgs, "; "))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestNLOCI020_MainOpenModeC(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "")
	pool := Open(t, context.Background())
	var n int
	if err := pool.QueryRow(context.Background(), "select 1").Scan(&n); err != nil || n != 1 {
		t.Fatalf("mode C query: %v n=%d", err, n)
	}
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

var (
	fixtureOnce sync.Once
	fixtureURL  string
	fixtureErr  error
)

func nloFixtureURL(t *testing.T) string {
	t.Helper()
	fixtureOnce.Do(func() {
		runtime, err := os.MkdirTemp("", "nlo-ci-runtime-*")
		if err != nil {
			fixtureErr = err
			return
		}
		data, err := os.MkdirTemp("", "nlo-ci-data-*")
		if err != nil {
			fixtureErr = err
			return
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fixtureErr = err
			return
		}
		port := uint32(ln.Addr().(*net.TCPAddr).Port)
		_ = ln.Close()
		pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
			Port(port).RuntimePath(runtime).DataPath(data).
			Database("freight_test").Username("freight").Password("freight").
			Version(embeddedpostgres.V16).Logger(io.Discard))
		if err := pg.Start(); err != nil {
			fixtureErr = err
			return
		}
		fixtureURL = fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/freight_test?sslmode=disable", port)
	})
	if fixtureErr != nil {
		t.Fatalf("fixture: %v", fixtureErr)
	}
	return fixtureURL
}

func adminCfg(t *testing.T, adminURL string) *pgxpool.Config {
	t.Helper()
	cfg, err := parseAndValidateTestDatabaseURL(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	admin := cfg.Copy()
	admin.ConnConfig.Database = "postgres"
	return admin
}

func createRaw(t *testing.T, adminURL, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, adminCfg(t, adminURL))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
}

func dropRaw(t *testing.T, adminURL, name string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, adminCfg(t, adminURL))
	if err != nil {
		return
	}
	defer pool.Close()
	_, _ = pool.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
}

func assertDB(t *testing.T, adminURL, name string, want bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, adminCfg(t, adminURL))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname=$1)`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists != want {
		t.Fatalf("db %s exists=%v want=%v", name, exists, want)
	}
}
