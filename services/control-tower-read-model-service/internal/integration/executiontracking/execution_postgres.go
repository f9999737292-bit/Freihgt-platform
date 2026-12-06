//go:build integration

package executiontracking

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	executionMigrationCeiling = 92
	ownedDBPrefix             = "freight_ct_exec_"
)

// startExecutionPostgres opens an isolated PostgreSQL pool for executiontracking
// integration tests using Modes A/B/C:
//
//	Mode A — REQUIRE_TEST_DATABASE=1: TEST_DATABASE_URL required; no embedded fallback.
//	Mode B — TEST_DATABASE_URL set without REQUIRE: use external DB; no embedded fallback on error.
//	Mode C — no external URL: local embedded PostgreSQL V16 (existing local pin).
func startExecutionPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := openExecutionPostgres(t)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func openExecutionPostgres(t *testing.T) (*pgxpool.Pool, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	t.Cleanup(cancel)

	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	requireExternal := requireTestDatabaseEnabled()

	if requireExternal && adminURL == "" {
		return nil, fmt.Errorf("TEST_DATABASE_URL is required when REQUIRE_TEST_DATABASE=1 (embedded PostgreSQL download is disabled in required mode)")
	}

	if adminURL != "" {
		if err := validateSafeTestDatabaseURL(adminURL); err != nil {
			return nil, err
		}
		pool, err := openExternalExecutionPostgres(ctx, t, adminURL)
		if err != nil {
			// Modes A/B: never fall back to embedded download.
			return nil, err
		}
		return pool, nil
	}

	return openEmbeddedExecutionPostgres(ctx, t)
}

func requireTestDatabaseEnabled() bool {
	v := strings.TrimSpace(os.Getenv("REQUIRE_TEST_DATABASE"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func openExternalExecutionPostgres(ctx context.Context, t *testing.T, adminURL string) (*pgxpool.Pool, error) {
	t.Helper()
	dbName, testURL, cleanup, err := createOwnedTempDatabase(ctx, adminURL)
	if err != nil {
		return nil, fmt.Errorf("create owned test database: %w", err)
	}
	t.Cleanup(func() { cleanup(context.Background()) })

	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		cleanup(context.Background())
		return nil, fmt.Errorf("connect owned test database %s: %w", dbName, redactErr(err))
	}
	t.Cleanup(pool.Close)

	if err := applyMigrationsThrough(ctx, pool, executionMigrationCeiling); err != nil {
		return nil, fmt.Errorf("apply migrations through %d on %s: %w", executionMigrationCeiling, dbName, redactErr(err))
	}
	t.Logf("executiontracking using owned external database=%s (no embedded download)", dbName)
	return pool, nil
}

func openEmbeddedExecutionPostgres(ctx context.Context, t *testing.T) (*pgxpool.Pool, error) {
	t.Helper()
	port := freePort(t)
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(port).
		RuntimePath(filepath.Join(t.TempDir(), "pg-runtime")).
		DataPath(filepath.Join(t.TempDir(), "pg-data")).
		Database("freight_ct_test").
		Username("freight").
		Password("freight").
		Version(embeddedpostgres.V16).
		Logger(io.Discard))
	if err := pg.Start(); err != nil {
		return nil, fmt.Errorf("start embedded postgres: %w", err)
	}
	t.Cleanup(func() { _ = pg.Stop() })

	dsn := fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/freight_ct_test?sslmode=disable", port)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("connect embedded postgres: %w", redactErr(err))
	}
	t.Cleanup(pool.Close)
	if err := applyMigrationsThrough(ctx, pool, executionMigrationCeiling); err != nil {
		return nil, fmt.Errorf("apply migrations through %d: %w", executionMigrationCeiling, redactErr(err))
	}
	t.Logf("executiontracking using local embedded PostgreSQL V16")
	return pool, nil
}

func validateSafeTestDatabaseURL(raw string) error {
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil {
			return fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
		}
		if u.Scheme != "postgres" && u.Scheme != "postgresql" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: unsupported scheme %q", u.Scheme)
		}
		host := strings.ToLower(u.Hostname())
		if host == "" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: empty host")
		}
		if !isLoopbackHost(host) {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: host %q rejected (only loopback test hosts are allowed)", host)
		}
		if looksLikeForbiddenEnvironment(host, u.Path) {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: target rejected as non-test environment")
		}
		user := ""
		if u.User != nil {
			user = strings.ToLower(u.User.Username())
		}
		if looksLikeProductionCredential(user) {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: production-like credentials rejected")
		}
		return nil
	}

	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}
	host := strings.ToLower(cfg.ConnConfig.Host)
	if !isLoopbackHost(host) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: host %q rejected (only loopback test hosts are allowed)", host)
	}
	if looksLikeForbiddenEnvironment(host, cfg.ConnConfig.Database) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: target rejected as non-test environment")
	}
	if looksLikeProductionCredential(strings.ToLower(cfg.ConnConfig.User)) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: production-like credentials rejected")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	}
}

func looksLikeForbiddenEnvironment(host, dbOrPath string) bool {
	combined := strings.ToLower(host + " " + dbOrPath)
	for _, needle := range []string{
		"staging", "production", "prod-", "-prod", "selectel",
		"amazonaws", "rds.amazonaws", "azure", "cloudsql",
	} {
		if strings.Contains(combined, needle) {
			return true
		}
	}
	db := strings.Trim(strings.ToLower(dbOrPath), "/")
	if idx := strings.LastIndex(db, "/"); idx >= 0 {
		db = db[idx+1:]
	}
	switch db {
	case "freight_platform", "bintrans_prod", "production", "staging":
		return true
	default:
		return false
	}
}

func looksLikeProductionCredential(user string) bool {
	switch user {
	case "postgres_prod", "freight_prod", "bintrans_prod", "root", "admin":
		return true
	default:
		return false
	}
}

func createOwnedTempDatabase(ctx context.Context, adminURL string) (dbName string, testURL string, cleanup func(context.Context), err error) {
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		return "", "", nil, fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}

	dbName = ownedDBPrefix + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	adminCfg := cfg.Copy()
	adminCfg.ConnConfig.Database = "postgres"

	adminPool, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		return "", "", nil, fmt.Errorf("connect admin database: %w", redactErr(err))
	}
	defer adminPool.Close()

	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		return "", "", nil, fmt.Errorf("create database %s: %w", dbName, redactErr(err))
	}

	testCfg := cfg.Copy()
	testCfg.ConnConfig.Database = dbName
	testURL = buildRedactedSafeDSN(testCfg)

	cleanup = func(cctx context.Context) {
		cadmin, cerr := pgxpool.NewWithConfig(cctx, adminCfg)
		if cerr != nil {
			return
		}
		defer cadmin.Close()
		// Cleanup is limited to the disposable database created by this run.
		_, _ = cadmin.Exec(cctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
	}
	return dbName, testURL, cleanup, nil
}

func buildRedactedSafeDSN(cfg *pgxpool.Config) string {
	user := url.QueryEscape(cfg.ConnConfig.User)
	pass := url.QueryEscape(cfg.ConnConfig.Password)
	host := cfg.ConnConfig.Host
	port := cfg.ConnConfig.Port
	db := cfg.ConnConfig.Database
	ssl := "disable"
	if cfg.ConnConfig.TLSConfig != nil {
		ssl = "require"
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s", user, pass, host, port, db, ssl)
}

func redactErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	redacted := redactSecrets(msg)
	if redacted == msg {
		return err
	}
	return fmt.Errorf("%s", redacted)
}

func redactSecrets(msg string) string {
	out := msg
	// Strip password segments from postgres URLs that may appear in driver errors.
	if strings.Contains(out, "://") {
		if u, err := url.Parse(out); err == nil && u.User != nil {
			if _, has := u.User.Password(); has {
				u.User = url.UserPassword(u.User.Username(), "***")
				out = u.String()
			}
		}
	}
	out = strings.ReplaceAll(out, "rfx_test:rfx_test", "rfx_test:***")
	out = strings.ReplaceAll(out, "freight:freight", "freight:***")
	return out
}

func formatErrorWithoutSecrets(err error) string {
	if err == nil {
		return ""
	}
	return redactSecrets(err.Error())
}
