//go:build integration

// Package testpg opens isolated PostgreSQL pools for Network Optimizer integration tests.
//
// Mode A — REQUIRE_TEST_DATABASE=1 requires TEST_DATABASE_URL and never starts embedded PostgreSQL.
// Mode B — TEST_DATABASE_URL set uses that database and does not fall back to embedded on failure.
// Mode C — neither set starts local embedded PostgreSQL V16 (existing library pin).
//
// Loopback alone does not prove the instance belongs to this test run. Modes A/B require a
// dedicated disposable test instance. Cleanup drops only a database this helper successfully created.
package testpg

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

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const ownedDBPrefix = "freight_nlo_ci_"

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

// Open returns a pool on a disposable database owned by this call.
func Open(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	pool, err := open(t, ctx)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func open(t *testing.T, ctx context.Context) (*pgxpool.Pool, error) {
	t.Helper()
	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	required, err := requireTestDatabaseMode()
	if err != nil {
		return nil, err
	}
	if required && adminURL == "" {
		return nil, fmt.Errorf("TEST_DATABASE_URL is required when REQUIRE_TEST_DATABASE=1 (embedded PostgreSQL download is disabled in required mode)")
	}
	if adminURL != "" {
		handle, testURL, err := createOwnedTempDatabase(ctx, t, adminURL, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
		if err != nil {
			return nil, err
		}
		t.Cleanup(func() { handle.Cleanup(context.Background()) })
		pool, err := pgxpool.New(ctx, testURL)
		if err != nil {
			handle.Cleanup(context.Background())
			return nil, fmt.Errorf("connect owned test database %s: %w", handle.name, redactErr(err))
		}
		t.Cleanup(pool.Close)
		t.Logf("nlo testpg using owned external database=%s (no embedded download)", handle.name)
		return pool, nil
	}
	return openEmbedded(t, ctx)
}

func requireTestDatabaseMode() (bool, error) {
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

func openEmbedded(t *testing.T, ctx context.Context) (*pgxpool.Pool, error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := uint32(ln.Addr().(*net.TCPAddr).Port)
	_ = ln.Close()
	// Bootstrap catalog must be on the admin allowlist. Do not use a private name that validation rejects.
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
	adminURL := fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/freight_test?sslmode=disable", port)
	handle, testURL, err := createOwnedTempDatabase(ctx, t, adminURL, ownedDBPrefix+strings.ReplaceAll(uuid.NewString(), "-", "")[:16])
	if err != nil {
		return nil, fmt.Errorf("embedded owned database: %w", err)
	}
	t.Cleanup(func() { handle.Cleanup(context.Background()) })
	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		return nil, fmt.Errorf("connect embedded owned database: %w", redactErr(err))
	}
	t.Cleanup(pool.Close)
	t.Logf("nlo testpg using local embedded PostgreSQL V16 database=%s", handle.name)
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
		if u.Host == "" || u.Hostname() == "" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: URL authority host is required (unix sockets and hostless URLs are rejected)")
		}
		if strings.Contains(u.Hostname(), ",") || !isAllowedTestHost(u.Hostname()) {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: host %q rejected (only dedicated loopback test hosts are allowed)", u.Hostname())
		}
		q := u.Query()
		for key := range q {
			lk := strings.ToLower(key)
			if _, ok := allowedConnKeywords[lk]; !ok || lk == "host" || lk == "dbname" || lk == "database" || lk == "port" || lk == "user" {
				return fmt.Errorf("unsafe TEST_DATABASE_URL: query parameter %q must not override connection identity", key)
			}
		}
		if strings.ToLower(q.Get("sslmode")) != "disable" {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: sslmode=disable is required")
		}
		return nil
	}
	settings, err := parseKeywordPairs(trimmed)
	if err != nil {
		return err
	}
	for key := range settings {
		if _, ok := allowedConnKeywords[key]; !ok {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: unsupported or ambiguous keyword %q rejected", key)
		}
	}
	if settings["host"] == "" || strings.Contains(settings["host"], ",") || !isAllowedTestHost(settings["host"]) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: host %q rejected (only dedicated loopback test hosts are allowed)", settings["host"])
	}
	if strings.ToLower(settings["sslmode"]) != "disable" {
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
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return nil, fmt.Errorf("unsafe TEST_DATABASE_URL: empty keyword/value connection string")
	}
	for _, field := range fields {
		parts := strings.SplitN(field, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("unsafe TEST_DATABASE_URL: invalid keyword/value token")
		}
		key := strings.ToLower(strings.TrimSpace(parts[0]))
		if key == "" {
			return nil, fmt.Errorf("unsafe TEST_DATABASE_URL: empty keyword")
		}
		out[key] = strings.TrimSpace(parts[1])
	}
	return out, nil
}

func validateEffectiveDriverConfig(cfg *pgxpool.Config, disposable bool, expectedDB string) error {
	if cfg == nil || cfg.ConnConfig == nil {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: missing driver config")
	}
	cc := cfg.ConnConfig
	host := strings.TrimSpace(cc.Host)
	if host == "" || strings.HasPrefix(host, "/") || strings.HasPrefix(host, "@") {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: unix socket target rejected")
	}
	if !isAllowedTestHost(host) {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective host %q rejected (only dedicated loopback test hosts are allowed)", host)
	}
	if cc.Port == 0 {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective port is required")
	}
	user := strings.ToLower(strings.TrimSpace(cc.User))
	if _, ok := allowedTestUsers[user]; !ok {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective username rejected (test user allowlist only)")
	}
	db := strings.TrimSpace(cc.Database)
	if db == "" {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective database is required")
	}
	if disposable {
		if expectedDB == "" || db != expectedDB || !strings.HasPrefix(db, ownedDBPrefix) {
			return fmt.Errorf("unsafe disposable database: effective database does not match owned name")
		}
	} else if _, ok := allowedAdminDBNames[db]; !ok {
		return fmt.Errorf("unsafe TEST_DATABASE_URL: effective admin/bootstrap database %q rejected (allowlist: postgres, freight_test)", db)
	}
	for i, fb := range cc.Fallbacks {
		if fb == nil || fb.Host != host || fb.Port != cc.Port || !isAllowedTestHost(fb.Host) {
			return fmt.Errorf("unsafe TEST_DATABASE_URL: fallback[%d] target differs from primary", i)
		}
	}
	return nil
}

func isAllowedTestHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if _, ok := allowedTestHosts[h]; ok {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

type cleanupReporter interface {
	Errorf(format string, args ...any)
}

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
	if !o.createdSuccessfully || o.cleanupStarted {
		return
	}
	o.cleanupStarted = true
	cadmin, err := pgxpool.NewWithConfig(ctx, o.adminCfg)
	if err != nil {
		o.report(fmt.Errorf("admin reconnect for DROP DATABASE %s failed: %w", o.name, redactErr(err)))
		return
	}
	defer cadmin.Close()
	if _, err := cadmin.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{o.name}.Sanitize()+" WITH (FORCE)"); err != nil {
		o.report(fmt.Errorf("DROP DATABASE %s failed: %w", o.name, redactErr(err)))
	}
}

func (o *ownedDatabase) report(err error) {
	if o.reporter == nil {
		return
	}
	o.reporter.Errorf("owned database cleanup error: %s", redactSecrets(err.Error()))
}

func createOwnedTempDatabase(ctx context.Context, reporter cleanupReporter, adminURL, dbName string) (*ownedDatabase, string, error) {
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
	handle := &ownedDatabase{reporter: reporter, name: dbName, adminCfg: adminCfg}
	adminPool, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		return handle, "", fmt.Errorf("connect admin database: %w", redactErr(err))
	}
	defer adminPool.Close()
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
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
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", user, pass, host, cfg.ConnConfig.Port, cfg.ConnConfig.Database)
}

func redactErr(err error) error {
	if err == nil {
		return nil
	}
	msg := redactSecrets(err.Error())
	if msg == err.Error() {
		return err
	}
	return fmt.Errorf("%s", msg)
}

func redactSecrets(msg string) string {
	out := urlPasswordPattern.ReplaceAllString(msg, `${1}***${3}`)
	return kvPasswordPattern.ReplaceAllString(out, `${1}***`)
}
