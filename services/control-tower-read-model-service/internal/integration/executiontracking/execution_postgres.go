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
	"regexp"
	"strings"
	"sync"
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

	// Network isolation contract (documented for operators):
	// Loopback alone does not prove the PostgreSQL instance belongs to the test run.
	// Supported external mode requires an explicitly dedicated disposable test instance
	// (GitHub Actions postgres service container or equivalent isolated local test DB)
	// that is not shared with staging/production workloads.
)

var (
	allowedTestHosts = map[string]struct{}{
		"localhost": {},
		"127.0.0.1": {},
		"::1":       {},
	}
	allowedAdminDBNames = map[string]struct{}{
		"postgres":     {},
		"freight_test": {},
	}
	allowedTestUsers = map[string]struct{}{
		"rfx_test": {},
		"freight":  {},
		"postgres": {},
	}
	allowedConnKeywords = map[string]struct{}{
		"host":            {},
		"port":            {},
		"dbname":          {},
		"database":        {},
		"user":            {},
		"password":        {},
		"sslmode":         {},
		"connect_timeout": {},
	}

	urlPasswordPattern = regexp.MustCompile(`(?i)(postgres(?:ql)?://[^:/?#\s]+:)([^@/\s]+)(@)`)
	kvPasswordPattern  = regexp.MustCompile(`(?i)((?:^|[;\s])password=)([^\s;]+)`)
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
	requireExternal, err := requireTestDatabaseMode()
	if err != nil {
		return nil, err
	}

	if requireExternal && adminURL == "" {
		return nil, fmt.Errorf("TEST_DATABASE_URL is required when REQUIRE_TEST_DATABASE=1 (embedded PostgreSQL download is disabled in required mode)")
	}

	if adminURL != "" {
		if _, err := parseAndValidateTestDatabaseURL(adminURL); err != nil {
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

func requireTestDatabaseMode() (required bool, err error) {
	v := strings.TrimSpace(os.Getenv("REQUIRE_TEST_DATABASE"))
	if v == "" {
		return false, nil
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("invalid REQUIRE_TEST_DATABASE=%q (allowed: unset|0|1|true|false|yes|no|on|off); refusing to silently disable required external mode", v)
	}
}

func requireTestDatabaseEnabled() bool {
	required, err := requireTestDatabaseMode()
	return err == nil && required
}

func openExternalExecutionPostgres(ctx context.Context, t *testing.T, adminURL string) (*pgxpool.Pool, error) {
	t.Helper()
	handle, testURL, err := createOwnedTempDatabase(ctx, t, adminURL)
	if err != nil {
		return nil, fmt.Errorf("create owned test database: %w", err)
	}
	t.Cleanup(func() { handle.Cleanup(context.Background()) })

	if _, err := parseAndValidateDisposableDatabaseURL(testURL, handle.name); err != nil {
		handle.Cleanup(context.Background())
		return nil, fmt.Errorf("disposable database target unsafe: %w", err)
	}

	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		handle.Cleanup(context.Background())
		return nil, fmt.Errorf("connect owned test database %s: %w", handle.name, redactErr(err))
	}
	t.Cleanup(pool.Close)

	if err := applyMigrationsThrough(ctx, pool, executionMigrationCeiling); err != nil {
		// Owned cleanup remains registered via t.Cleanup; report migration failure without hiding it.
		return nil, fmt.Errorf("apply migrations through %d on %s: %w", executionMigrationCeiling, handle.name, redactErr(err))
	}
	t.Logf("executiontracking using owned external database=%s (no embedded download)", handle.name)
	return pool, nil
}

func openEmbeddedExecutionPostgres(ctx context.Context, t *testing.T) (*pgxpool.Pool, error) {
	t.Helper()
	port := freePort(t)
	// Mode C bootstrap catalog must match allowedAdminDBNames (freight_test).
	// Do not use a distinct embedded-only catalog name that fails effective validation.
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(port).
		RuntimePath(filepath.Join(t.TempDir(), "pg-runtime")).
		DataPath(filepath.Join(t.TempDir(), "pg-data")).
		Database("freight_test").
		Username("freight").
		Password("freight").
		Version(embeddedpostgres.V16).
		Logger(io.Discard))
	if err := pg.Start(); err != nil {
		return nil, fmt.Errorf("start embedded postgres: %w", err)
	}
	t.Cleanup(func() { _ = pg.Stop() })

	dsn := fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/freight_test?sslmode=disable", port)
	if _, err := parseAndValidateTestDatabaseURL(dsn); err != nil {
		return nil, fmt.Errorf("embedded DSN failed safety validation: %w", err)
	}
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

func parseAndValidateTestDatabaseURL(raw string) (*pgxpool.Config, error) {
	if err := rejectUnsupportedConnStringShape(raw); err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}
	if err := validateEffectiveDriverConfig(cfg, false, ""); err != nil {
		return nil, err
	}
	return cfg, nil
}

func parseAndValidateDisposableDatabaseURL(raw, expectedDB string) (*pgxpool.Config, error) {
	if err := rejectUnsupportedConnStringShape(raw); err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse disposable database URL: %w", err)
	}
	if err := validateEffectiveDriverConfig(cfg, true, expectedDB); err != nil {
		return nil, err
	}
	return cfg, nil
}

func rejectUnsupportedConnStringShape(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: empty")
	}
	if strings.HasPrefix(trimmed, "postgres://") || strings.HasPrefix(trimmed, "postgresql://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
		}
		if u.Scheme != "postgres" && u.Scheme != "postgresql" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: unsupported scheme %q", u.Scheme)
		}
		if u.Host == "" || u.Hostname() == "" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: URL authority host is required (unix sockets and hostless URLs are rejected)")
		}
		if strings.Contains(u.Hostname(), ",") {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: multiple hosts are rejected")
		}
		if !isAllowedTestHost(u.Hostname()) {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: host %q rejected (only dedicated loopback test hosts are allowed)", u.Hostname())
		}
		q := u.Query()
		for key := range q {
			lk := strings.ToLower(key)
			if _, ok := allowedConnKeywords[lk]; !ok {
				return fmt.Errorf("unsafe TEST_DATABASE_URL: unsupported or ambiguous query parameter %q rejected", key)
			}
			if lk == "host" || lk == "hostaddr" || lk == "dbname" || lk == "database" || lk == "port" || lk == "user" {
				// Query overrides that can rewrite authority/path identity are rejected.
				return fmt.Errorf("unsafe TEST_DATABASE_URL: query parameter %q must not override connection identity", key)
			}
		}
		ssl := strings.ToLower(q.Get("sslmode"))
		if ssl != "disable" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: sslmode=disable is required (got %q)", ssl)
		}
		return nil
	}

	// Keyword/value form.
	settings, err := parseKeywordPairs(trimmed)
	if err != nil {
		return err
	}
	for key := range settings {
		if _, ok := allowedConnKeywords[key]; !ok {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: unsupported or ambiguous keyword %q rejected", key)
		}
	}
	if settings["host"] == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: host keyword is required (refusing environment/service defaults)")
	}
	if strings.Contains(settings["host"], ",") {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: multiple hosts are rejected")
	}
	if !isAllowedTestHost(settings["host"]) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: host %q rejected (only dedicated loopback test hosts are allowed)", settings["host"])
	}
	if _, hasService := settings["service"]; hasService {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: service keyword rejected")
	}
	ssl := strings.ToLower(settings["sslmode"])
	if ssl != "disable" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: sslmode=disable is required")
	}
	if settings["dbname"] == "" && settings["database"] == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: dbname/database keyword is required")
	}
	if settings["user"] == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: user keyword is required")
	}
	return nil
}

func parseKeywordPairs(raw string) (map[string]string, error) {
	out := map[string]string{}
	// Minimal parser aligned with libpq keyword/value: space-separated key=value.
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return nil, fmt.Errorf("unsafe TEST_DATABASE_URL: empty keyword/value connection string")
	}
	for _, field := range fields {
		parts := strings.SplitN(field, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("unsafe TEST_DATABASE_URL: invalid keyword/value token %q", field)
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		val := strings.TrimSpace(parts[1])
		if key == "" {
			return nil, fmt.Errorf("unsafe TEST_DATABASE_URL: empty keyword")
		}
		out[key] = val
	}
	return out, nil
}

func validateEffectiveDriverConfig(cfg *pgxpool.Config, disposable bool, expectedDB string) error {
	if cfg == nil || cfg.ConnConfig == nil {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: missing driver config")
	}
	cc := cfg.ConnConfig
	host := strings.TrimSpace(cc.Host)
	if host == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective host is empty (unix sockets unsupported)")
	}
	if strings.HasPrefix(host, "/") || strings.HasPrefix(host, "@") {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: unix socket target %q rejected", host)
	}
	if _, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(normalizeHostForJoin(host), fmt.Sprintf("%d", cc.Port))); err != nil && !isLoopbackHost(host) {
		// ResolveTCPAddr may fail for ::1 formatting; loopback allowlist still applies below.
		_ = err
	}
	if !isAllowedTestHost(host) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective host %q rejected (only dedicated loopback test hosts are allowed)", host)
	}
	if cc.Port == 0 {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective port is required")
	}
	user := strings.ToLower(strings.TrimSpace(cc.User))
	if _, ok := allowedTestUsers[user]; !ok {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective username %q rejected (test user allowlist only)", cc.User)
	}
	db := strings.TrimSpace(cc.Database)
	if db == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective database is required")
	}
	if disposable {
		if expectedDB == "" || db != expectedDB {
			return fmt.Errorf("unsafe disposable database: effective database %q does not match owned name %q", db, expectedDB)
		}
		if !strings.HasPrefix(db, ownedDBPrefix) {
			return fmt.Errorf("unsafe disposable database: name %q missing ownership prefix", db)
		}
	} else {
		if _, ok := allowedAdminDBNames[db]; !ok {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: effective admin/bootstrap database %q rejected (allowlist: postgres, freight_test)", db)
		}
	}
	if len(cc.Fallbacks) > 0 {
		for i, fb := range cc.Fallbacks {
			if fb == nil {
				return fmt.Errorf("unsafe TEST_DATABASE_URL: nil fallback config")
			}
			if fb.Host != host || fb.Port != cc.Port {
				return fmt.Errorf("unsafe TEST_DATABASE_URL: fallback[%d] target %q:%d differs from primary %q:%d", i, fb.Host, fb.Port, host, cc.Port)
			}
			if !isAllowedTestHost(fb.Host) {
				return fmt.Errorf("unsafe TEST_DATABASE_URL: fallback[%d] host %q rejected", i, fb.Host)
			}
		}
	}
	return nil
}

func normalizeHostForJoin(host string) string {
	if host == "::1" {
		return "[::1]"
	}
	return host
}

func isAllowedTestHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if _, ok := allowedTestHosts[h]; ok {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHost(host string) bool {
	return isAllowedTestHost(host)
}

type cleanupReporter interface {
	Errorf(format string, args ...any)
}

// ownedDatabase tracks CREATE success before authorizing DROP of that exact name.
type ownedDatabase struct {
	reporter            cleanupReporter
	name                string
	adminCfg            *pgxpool.Config
	createdSuccessfully bool
	cleanupStarted      bool
	mu                  sync.Mutex
}

func (o *ownedDatabase) Cleanup(ctx context.Context) {
	if o == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.createdSuccessfully {
		// CREATE was not confirmed for this helper; never DROP by name/prefix alone.
		return
	}
	if o.cleanupStarted {
		// Repeated cleanup is a no-op after the first attempt is recorded.
		return
	}
	o.cleanupStarted = true

	cadmin, err := pgxpool.NewWithConfig(ctx, o.adminCfg)
	if err != nil {
		o.reportCleanupErr(fmt.Errorf("admin reconnect for DROP DATABASE %s failed: %w", o.name, redactErr(err)))
		return
	}
	defer cadmin.Close()

	_, err = cadmin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{o.name}.Sanitize()+" WITH (FORCE)")
	if err != nil {
		o.reportCleanupErr(fmt.Errorf("DROP DATABASE %s failed: %w", o.name, redactErr(err)))
		return
	}
}

func (o *ownedDatabase) reportCleanupErr(err error) {
	if o.reporter == nil {
		return
	}
	o.reporter.Errorf("owned database cleanup error: %s", formatErrorWithoutSecrets(err))
}

func createOwnedTempDatabase(ctx context.Context, t *testing.T, adminURL string) (*ownedDatabase, string, error) {
	t.Helper()
	return createOwnedTempDatabaseNamed(ctx, t, adminURL, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
}

func createOwnedTempDatabaseNamed(ctx context.Context, reporter cleanupReporter, adminURL, dbName string) (*ownedDatabase, string, error) {
	if !strings.HasPrefix(dbName, ownedDBPrefix) {
		return nil, "", fmt.Errorf("refusing to create database without ownership prefix")
	}

	cfg, err := parseAndValidateTestDatabaseURL(adminURL)
	if err != nil {
		return nil, "", err
	}

	adminCfg := cfg.Copy()
	adminCfg.ConnConfig.Database = "postgres"
	if err := validateEffectiveDriverConfig(adminCfg, false, ""); err != nil {
		return nil, "", fmt.Errorf("admin connection target unsafe: %w", err)
	}

	handle := &ownedDatabase{
		reporter: reporter,
		name:     dbName,
		adminCfg: adminCfg,
	}

	adminPool, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		return handle, "", fmt.Errorf("connect admin database: %w", redactErr(err))
	}
	defer adminPool.Close()

	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		// CREATE not confirmed — cleanup must not DROP.
		return handle, "", fmt.Errorf("create database %s: %w", dbName, redactErr(err))
	}
	handle.createdSuccessfully = true

	testCfg := cfg.Copy()
	testCfg.ConnConfig.Database = dbName
	testURL := buildSafeDSN(testCfg)
	if _, err := parseAndValidateDisposableDatabaseURL(testURL, dbName); err != nil {
		handle.Cleanup(ctx)
		return handle, "", err
	}
	return handle, testURL, nil
}

func buildSafeDSN(cfg *pgxpool.Config) string {
	user := url.QueryEscape(cfg.ConnConfig.User)
	pass := url.QueryEscape(cfg.ConnConfig.Password)
	host := cfg.ConnConfig.Host
	if host == "::1" {
		host = "[::1]"
	}
	port := cfg.ConnConfig.Port
	db := cfg.ConnConfig.Database
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", user, pass, host, port, db)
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
	out = urlPasswordPattern.ReplaceAllString(out, `${1}***${3}`)
	out = kvPasswordPattern.ReplaceAllString(out, `${1}***`)
	return out
}

func formatErrorWithoutSecrets(err error) string {
	if err == nil {
		return ""
	}
	return redactSecrets(err.Error())
}
