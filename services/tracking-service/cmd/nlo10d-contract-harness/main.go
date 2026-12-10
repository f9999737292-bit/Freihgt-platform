// Command nlo10d-contract-harness is a test-only loopback process.
// It is not a production server and is not registered in the tracking runtime.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/tracking-service/internal/config"
	"github.com/freight-platform/tracking-service/internal/http/handlers"
	"github.com/freight-platform/tracking-service/internal/repository"
	"github.com/freight-platform/tracking-service/internal/service"
)

const token = "nlo-1.0d-harness-token"

// ownedDatabaseCleanupSuccess is emitted on stderr only after DROP returns.
// It records command completion. It does not independently prove the database
// still existed when DROP DATABASE IF EXISTS ran.
const ownedDatabaseCleanupSuccess = "OWNED_DATABASE_CLEANUP=SUCCESS"

var (
	callerTenant  = uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1")
	foreignTenant = uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1")
	shipmentKnown = uuid.MustParse("00000000-0000-4000-8000-000000000001")
	shipmentZero  = uuid.MustParse("00000000-0000-4000-8000-000000000002")
	shipmentNull  = uuid.MustParse("00000000-0000-4000-8000-000000000003")
	shipmentMiss  = uuid.MustParse("00000000-0000-4000-8000-000000000004")
	shipmentNoETA = uuid.MustParse("00000000-0000-4000-8000-000000000005")

	lookupMigrationFiles = []string{
		"000026_add_shipment_telemetry_foundation_v0.7.0.up.sql",
		"000027_add_shipment_eta_intelligence_v0.7.1.up.sql",
	}
	ownedDatabaseNamePattern = regexp.MustCompile(`^nlo10d_[0-9a-f]{8}$`)
	urlPasswordPattern       = regexp.MustCompile(`(?i)(postgres(?:ql)?://[^:/?#\s]+:)([^@/\s]+)(@)`)
	kvPasswordPattern        = regexp.MustCompile(`(?i)((?:^|[;\s])password=)([^\s;]+)`)
	allowedTestHosts         = map[string]struct{}{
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
)

type databaseMode int

const (
	modeNone databaseMode = iota
	modeEmbedded
	modeExternal
)

func main() {
	if err := run(); err != nil {
		exitErr(err)
	}
}

func run() error {
	return bootstrapHarness(os.Getenv("REQUIRE_TEST_DATABASE"), os.Getenv("TEST_DATABASE_URL"), startEmbeddedPostgres, runWithAdminURL)
}

func bootstrapHarness(requireRaw, urlRaw string, startEmbedded func() (string, func(), error), connect func(adminURL string, external bool) error) error {
	mode, err := resolveDatabaseMode(requireRaw, urlRaw)
	if err != nil {
		return err
	}
	switch mode {
	case modeExternal:
		return connect(strings.TrimSpace(urlRaw), true)
	case modeEmbedded:
		adminURL, stop, err := startEmbedded()
		if stop != nil {
			defer stop()
		}
		if err != nil {
			return err
		}
		return connect(adminURL, false)
	default:
		return fmt.Errorf("database mode not selected")
	}
}

func resolveDatabaseMode(requireRaw, urlRaw string) (databaseMode, error) {
	required, err := parseRequireTestDatabase(requireRaw)
	if err != nil {
		return modeNone, err
	}
	urlRaw = strings.TrimSpace(urlRaw)
	if required && urlRaw == "" {
		return modeNone, fmt.Errorf("TEST_DATABASE_URL is required when REQUIRE_TEST_DATABASE=1 (embedded PostgreSQL is disabled in required mode)")
	}
	if urlRaw != "" {
		if _, err := parseAndValidateExternalAdminURL(urlRaw); err != nil {
			return modeNone, err
		}
		return modeExternal, nil
	}
	return modeEmbedded, nil
}

func parseRequireTestDatabase(raw string) (bool, error) {
	v := strings.TrimSpace(raw)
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

func runWithAdminURL(adminURL string, external bool) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dbName, err := newOwnedDatabaseName()
	if err != nil {
		return err
	}
	pool, drop, err := openOwnedDatabase(ctx, adminURL, dbName, external)
	if drop != nil {
		defer func() {
			cerr := drop()
			if cerr == nil {
				return
			}
			cerr = redactErr(cerr)
			if err == nil {
				err = fmt.Errorf("database cleanup failed: %w", cerr)
				return
			}
			err = fmt.Errorf("%s; database cleanup failed: %v", redactSecrets(err.Error()), cerr)
		}()
	}
	if err != nil {
		return err
	}
	if err = applyLookupMigrations(ctx, pool); err != nil {
		return err
	}
	recordedAt := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Second)
	observedAt := recordedAt
	if err = seed(ctx, pool, recordedAt, observedAt); err != nil {
		return err
	}

	cfg := config.Config{
		FreshnessPolicy:      config.FreshnessConfig{FreshThreshold: 10 * time.Minute, StaleThreshold: 30 * time.Minute},
		ETAFreshnessPolicy:   config.FreshnessConfig{FreshThreshold: 15 * time.Minute, StaleThreshold: 60 * time.Minute},
		InternalServiceToken: token,
	}
	trackingRepo := repository.NewTrackingRepository(pool)
	etaRepo := repository.NewETARepository(pool)
	query := service.NewTrackingQueryService(trackingRepo, service.NewStateEvaluator(trackingRepo, cfg), cfg)
	etaQuery := service.NewETAQueryService(etaRepo, service.NewETAStateEvaluator(etaRepo, cfg))
	lookup := handlers.NewInternalHandler(query, token)
	etaLookup := handlers.NewETAInternalHandler(etaQuery, token)

	router := chi.NewRouter()
	router.Post("/internal/v1/tracking/states/lookup", lookup.LookupStates)
	router.Post("/internal/v1/tracking/eta/lookup", etaLookup.LookupDelivery)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := &http.Server{Handler: router}
	go server.Serve(listener)

	fmt.Printf("NLO10D_URL=http://%s\n", listener.Addr().String())
	fmt.Printf("NLO10D_RECORDED_AT=%s\n", recordedAt.Format(time.RFC3339))
	fmt.Printf("NLO10D_OBSERVED_AT=%s\n", observedAt.Format(time.RFC3339))
	os.Stdout.Sync()
	_, _ = io.Copy(io.Discard, os.Stdin)
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = server.Shutdown(shutdownCtx)
	listener.Close()
	return nil
}

func startEmbeddedPostgres() (string, func(), error) {
	root, err := os.MkdirTemp("", "nlo10d-pg-")
	if err != nil {
		return "", nil, err
	}
	port, err := freePort()
	if err != nil {
		os.RemoveAll(root)
		return "", nil, err
	}
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(uint32(port)).
		RuntimePath(filepath.Join(root, "runtime")).
		DataPath(filepath.Join(root, "data")).
		Database("postgres").
		Username("nlo10d").
		Password("nlo10d").
		Version(embeddedpostgres.V16).
		Logger(io.Discard))
	if err := pg.Start(); err != nil {
		os.RemoveAll(root)
		return "", nil, err
	}
	stop := func() {
		_ = pg.Stop()
		_ = os.RemoveAll(root)
	}
	adminURL := fmt.Sprintf("postgres://nlo10d:nlo10d@127.0.0.1:%d/postgres?sslmode=disable", port)
	return adminURL, stop, nil
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func newOwnedDatabaseName() (string, error) {
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	if len(id) < 8 {
		return "", fmt.Errorf("refusing to create a database with a short suffix")
	}
	name := "nlo10d_" + id[:8]
	if err := validateOwnedDatabaseName(name); err != nil {
		return "", err
	}
	return name, nil
}

func validateOwnedDatabaseName(name string) error {
	if !ownedDatabaseNamePattern.MatchString(name) {
		return fmt.Errorf("refusing database name %q outside the nlo10d_ namespace", name)
	}
	return nil
}

func rejectPreexistingDatabase(exists bool, name string) error {
	if err := validateOwnedDatabaseName(name); err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("refusing to adopt pre-existing database %s", name)
	}
	return nil
}

func ownedCleanupStatement(created bool, name string) (string, error) {
	if !created {
		return "", fmt.Errorf("cleanup refused: database creation was not confirmed")
	}
	if err := validateOwnedDatabaseName(name); err != nil {
		return "", err
	}
	return "DROP DATABASE IF EXISTS " + pgx.Identifier{name}.Sanitize() + " WITH (FORCE)", nil
}

func openOwnedDatabase(ctx context.Context, adminURL, dbName string, external bool) (*pgxpool.Pool, func() error, error) {
	if err := validateOwnedDatabaseName(dbName); err != nil {
		return nil, nil, err
	}
	cfg, err := parseAdminConfig(adminURL, external)
	if err != nil {
		return nil, nil, err
	}
	adminCfg := cfg.Copy()
	adminCfg.ConnConfig.Database = "postgres"
	if external {
		if err := validateEffectiveDriverConfig(adminCfg); err != nil {
			return nil, nil, fmt.Errorf("admin connection target unsafe: %w", err)
		}
	} else if !isAllowedTestHost(adminCfg.ConnConfig.Host) {
		return nil, nil, fmt.Errorf("embedded admin host rejected")
	}
	admin, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		return nil, nil, fmt.Errorf("connect admin database: %w", redactErr(err))
	}
	var exists bool
	if err := admin.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, dbName).Scan(&exists); err != nil {
		admin.Close()
		return nil, nil, fmt.Errorf("database ownership lookup failed: %w", redactErr(err))
	}
	if err := rejectPreexistingDatabase(exists, dbName); err != nil {
		admin.Close()
		return nil, nil, err
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		admin.Close()
		return nil, nil, fmt.Errorf("create database %s: %w", dbName, redactErr(err))
	}
	drop := newOwnedCleanup(admin, dbName)
	testCfg := adminCfg.Copy()
	testCfg.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, testCfg)
	if err != nil {
		return nil, drop, fmt.Errorf("connect owned database %s: %w", dbName, redactErr(err))
	}
	return pool, func() error {
		pool.Close()
		return drop()
	}, nil
}

func newOwnedCleanup(admin *pgxpool.Pool, name string) func() error {
	var once sync.Once
	var cerr error
	return func() error {
		once.Do(func() {
			stmt, err := ownedCleanupStatement(true, name)
			if err != nil {
				cerr = err
				admin.Close()
				return
			}
			_, err = admin.Exec(context.Background(), stmt)
			admin.Close()
			if err != nil {
				cerr = fmt.Errorf("DROP DATABASE %s failed: %w", name, redactErr(err))
				return
			}
			cerr = reportOwnedCleanupResult(os.Stderr, nil)
		})
		return cerr
	}
}

func reportOwnedCleanupResult(w io.Writer, dropErr error) error {
	if dropErr != nil {
		return dropErr
	}
	if w == nil {
		return fmt.Errorf("owned database cleanup diagnostic writer is missing")
	}
	if _, err := fmt.Fprintln(w, ownedDatabaseCleanupSuccess); err != nil {
		return fmt.Errorf("owned database cleanup diagnostic failed: %w", err)
	}
	return nil
}

func parseAdminConfig(raw string, external bool) (*pgxpool.Config, error) {
	if external {
		return parseAndValidateExternalAdminURL(raw)
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse embedded admin URL: %s", redactSecrets(err.Error()))
	}
	return cfg, nil
}

func parseAndValidateExternalAdminURL(raw string) (*pgxpool.Config, error) {
	if err := rejectUnsupportedConnStringShape(raw); err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse TEST_DATABASE_URL: %s", redactSecrets(err.Error()))
	}
	if err := validateEffectiveDriverConfig(cfg); err != nil {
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
			return fmt.Errorf("parse TEST_DATABASE_URL: %s", redactSecrets(err.Error()))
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

func validateEffectiveDriverConfig(cfg *pgxpool.Config) error {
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
	if _, ok := allowedAdminDBNames[db]; !ok {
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

func applyLookupMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	dir, err := migrationsDir()
	if err != nil {
		return err
	}
	for _, name := range lookupMigrationFiles {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("%s: %w", name, redactErr(err))
		}
	}
	return nil
}

func migrationsDir() (string, error) {
	for _, candidate := range []string{
		filepath.Join("..", "..", "infrastructure", "migrations"),
		filepath.Join("..", "..", "..", "infrastructure", "migrations"),
	} {
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("migrations directory not found")
}

func seed(ctx context.Context, pool *pgxpool.Pool, recordedAt, observedAt time.Time) error {
	arrival := time.Date(2026, 11, 12, 18, 0, 0, 0, time.UTC)
	foreignArrival := time.Date(2026, 11, 12, 23, 0, 0, 0, time.UTC)
	if err := insertBinding(ctx, pool, callerTenant, shipmentKnown, "dev-known"); err != nil {
		return err
	}
	if err := insertBinding(ctx, pool, callerTenant, shipmentZero, "dev-zero"); err != nil {
		return err
	}
	if err := insertBinding(ctx, pool, callerTenant, shipmentNull, "dev-null"); err != nil {
		return err
	}
	if err := insertBinding(ctx, pool, foreignTenant, shipmentKnown, "dev-foreign"); err != nil {
		return err
	}
	if err := insertState(ctx, pool, callerTenant, shipmentKnown, f64(55.751244), f64(37.618423), &recordedAt); err != nil {
		return err
	}
	if err := insertState(ctx, pool, callerTenant, shipmentZero, f64(0), f64(37.618423), &recordedAt); err != nil {
		return err
	}
	if err := insertState(ctx, pool, callerTenant, shipmentNull, nil, nil, nil); err != nil {
		return err
	}
	if err := insertState(ctx, pool, foreignTenant, shipmentKnown, f64(59.939095), f64(30.315868), &recordedAt); err != nil {
		return err
	}
	if err := insertETA(ctx, pool, callerTenant, shipmentKnown, &arrival, &observedAt); err != nil {
		return err
	}
	if err := insertETA(ctx, pool, callerTenant, shipmentNoETA, nil, nil); err != nil {
		return err
	}
	return insertETA(ctx, pool, foreignTenant, shipmentKnown, &foreignArrival, &observedAt)
}

func insertBinding(ctx context.Context, pool *pgxpool.Pool, tenant, shipment uuid.UUID, device string) error {
	_, err := pool.Exec(ctx, `
INSERT INTO tracking.shipment_tracking_binding
	(tenant_id, shipment_id, provider_code, provider_device_id, status)
VALUES ($1,$2,'nlo10d',$3,'active')`, tenant, shipment, device)
	return err
}

func insertState(ctx context.Context, pool *pgxpool.Pool, tenant, shipment uuid.UUID, lat, lon *float64, recordedAt *time.Time) error {
	_, err := pool.Exec(ctx, `
INSERT INTO tracking.shipment_tracking_state
	(tenant_id, shipment_id, tracking_status, provider_code, last_latitude, last_longitude,
	 last_recorded_at, last_received_at, freshness_status, quality_status, age_seconds)
VALUES ($1,$2,'lost','nlo10d',$3,$4,$5,$5,'lost','poor',999999)`, tenant, shipment, lat, lon, recordedAt)
	return err
}

func insertETA(ctx context.Context, pool *pgxpool.Pool, tenant, shipment uuid.UUID, arrival, observed *time.Time) error {
	_, err := pool.Exec(ctx, `
INSERT INTO tracking.shipment_eta_state
	(tenant_id, shipment_id, target_type, status, estimated_arrival_at, source_type, provider_code,
	 source_observed_at, received_at, freshness_status, quality_status)
VALUES ($1,$2,'delivery','expired',$3,'provider_eta','nlo10d',$4,$4,'expired','poor')`,
		tenant, shipment, arrival, observed)
	return err
}

func f64(v float64) *float64 { return &v }

func exitErr(err error) {
	if err == nil {
		return
	}
	msg := redactSecrets(err.Error())
	fmt.Fprintln(os.Stderr, msg)
	panic(msg)
}
