package writegrant

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/shared-go/writeauthority"
)

func TestGRANT012DurableReplayAndMigrationChain(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	url := startIsolatedPostgres(t, ctx)
	if err := applyMigrationFiles(ctx, url, "*.up.sql"); err != nil {
		t.Fatalf("105 to 107 up: %v", err)
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	claims := sampleClaims()
	if err := withTx(ctx, pool, func(tx pgx.Tx) error {
		replay, err := Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
		if err != nil || replay {
			return fmt.Errorf("first spend replay=%t err=%v", replay, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	pool.Close()
	restarted, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if err := withTx(ctx, restarted, func(tx pgx.Tx) error {
		replay, err := Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
		if err != nil || !replay {
			return fmt.Errorf("restart replay=%t err=%v", replay, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := restarted.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, claims.JWTID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("spent rows=%d", n)
	}

	other := sampleClaims()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- withTx(ctx, restarted, func(tx pgx.Tx) error {
				_, err := Spend(WithVerified(ctx, Verified{Claims: other}), tx)
				return err
			})
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && err != ErrConflict {
			t.Fatal(err)
		}
	}
	if err := restarted.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, other.JWTID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("concurrent rows=%d", n)
	}

	rolled := sampleClaims()
	tx, err := restarted.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Spend(WithVerified(ctx, Verified{Claims: rolled}), tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE grant_probe(id int) ON COMMIT DROP`); err == nil {
		_, _ = tx.Exec(ctx, `INSERT INTO grant_probe(id) VALUES (1)`)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := restarted.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, rolled.JWTID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("rolled back rows=%d", n)
	}

	tenant := uuid.NewString()
	company := uuid.NewString()
	documentA := uuid.NewString()
	documentB := uuid.NewString()
	if err := withTx(ctx, restarted, func(tx pgx.Tx) error {
		return InsertCreateIdempotency(ctx, tx, tenant, company, "same-key", strings.Repeat("ab", 32), documentA, uuid.NewString())
	}); err != nil {
		t.Fatal(err)
	}
	err = withTx(ctx, restarted, func(tx pgx.Tx) error {
		return InsertCreateIdempotency(ctx, tx, tenant, company, "same-key", strings.Repeat("cd", 32), documentB, uuid.NewString())
	})
	if err != ErrConflict {
		t.Fatalf("fingerprint conflict err=%v", err)
	}
	var storedDoc string
	if err := restarted.QueryRow(ctx, `SELECT document_id::text FROM documents.document_create_idempotency WHERE idempotency_key = 'same-key'`).Scan(&storedDoc); err != nil {
		t.Fatal(err)
	}
	if storedDoc != documentA {
		t.Fatalf("document=%s", storedDoc)
	}

	if _, err := restarted.Exec(ctx, `SELECT documents.purge_expired_write_grants()`); err != nil {
		t.Fatal(err)
	}
	if err := restarted.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, claims.JWTID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("live replay marker removed, rows=%d", n)
	}
	if err := assertLeastPrivilege(ctx, restarted); err != nil {
		t.Fatal(err)
	}

	if err := execSQL(ctx, url, "infrastructure/migrations/000107_document_create_idempotency.down.sql"); err != nil {
		t.Fatalf("down 107: %v", err)
	}
	if err := execSQL(ctx, url, "infrastructure/migrations/000106_write_grant_spent.down.sql"); err != nil {
		t.Fatalf("down 106: %v", err)
	}
	var rel *string
	if err := restarted.QueryRow(ctx, `SELECT to_regclass('documents.write_grant_spent')::text`).Scan(&rel); err != nil {
		t.Fatal(err)
	}
	if rel != nil {
		t.Fatalf("ledger still present: %s", *rel)
	}
	if err := execSQL(ctx, url, "infrastructure/migrations/000106_write_grant_spent.up.sql"); err != nil {
		t.Fatalf("reapply 106: %v", err)
	}
	if err := execSQL(ctx, url, "infrastructure/migrations/000107_document_create_idempotency.up.sql"); err != nil {
		t.Fatalf("reapply 107: %v", err)
	}
	if err := execSQL(ctx, url, "infrastructure/migrations/000106_write_grant_spent.up.sql"); err == nil {
		t.Fatal("second 106 apply succeeded")
	}
}

func assertLeastPrivilege(ctx context.Context, pool *pgxpool.Pool) error {
	var insertAllowed, deleteAllowed bool
	if err := pool.QueryRow(ctx, `SELECT has_table_privilege('document_runtime', 'documents.write_grant_spent', 'INSERT'), has_table_privilege('document_runtime', 'documents.write_grant_spent', 'DELETE')`).Scan(&insertAllowed, &deleteAllowed); err != nil {
		return err
	}
	if !insertAllowed || deleteAllowed {
		return fmt.Errorf("document_runtime insert=%t delete=%t", insertAllowed, deleteAllowed)
	}
	if _, err := pool.Exec(ctx, `GRANT document_runtime TO CURRENT_USER`); err != nil {
		return err
	}
	tenantID := uuid.NewString()
	otherTenant := uuid.NewString()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE document_runtime`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO documents.write_grant_spent (
			jti, iss, aud, operation, tenant_id, company_id, subject_id,
			request_binding_hash, resource_type, expires_at
		) VALUES ($1, 'bintrans/api-gateway', 'bintrans/document-service', 'document.create', $2, $3, $3, $4, 'parent_resource', now() + interval '1 hour')`,
		uuid.NewString(), tenantID, uuid.NewString(), strings.Repeat("ab", 32)); err != nil {
		return fmt.Errorf("tenant insert: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO documents.write_grant_spent (
			jti, iss, aud, operation, tenant_id, company_id, subject_id,
			request_binding_hash, resource_type, expires_at
		) VALUES ($1, 'bintrans/api-gateway', 'bintrans/document-service', 'document.create', $2, $3, $3, $4, 'parent_resource', now() + interval '1 hour')`,
		uuid.NewString(), otherTenant, uuid.NewString(), strings.Repeat("cd", 32)); err == nil {
		return fmt.Errorf("foreign tenant insert was allowed")
	}
	return nil
}

func sampleClaims() writeauthority.GrantClaims {
	return writeauthority.GrantClaims{
		Issuer: writeauthority.IssuerGateway, Audience: writeauthority.Audience, KeyID: "gw-test",
		Subject: uuid.NewString(), ActKind: writeauthority.ActKindUser, ActService: writeauthority.ActServiceGateway,
		TenantID: uuid.NewString(), CompanyID: uuid.NewString(), Operation: writeauthority.OpDocumentCreate,
		ResourceType: writeauthority.ResourceParentResource, JWTID: uuid.NewString(),
		RequestBindingHash: strings.Repeat("ab", 32), ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}
}

func withTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func startIsolatedPostgres(t *testing.T, ctx context.Context) string {
	t.Helper()
	if admin := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); admin != "" && os.Getenv("REQUIRE_TEST_DATABASE") == "1" {
		name := "b1_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
		if err := execAdmin(ctx, admin, "CREATE DATABASE "+name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = execAdmin(context.Background(), admin, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)") })
		return replaceDB(admin, name)
	}
	port := freePort(t)
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(port).
		RuntimePath(filepath.Join(t.TempDir(), "pg-runtime")).
		DataPath(filepath.Join(t.TempDir(), "pg-data")).
		Database("freight_b1").
		Username("freight").
		Password("freight").
		Version(embeddedpostgres.V16))
	if err := pg.Start(); err != nil {
		t.Fatalf("start embedded postgres: %v", err)
	}
	t.Cleanup(func() { _ = pg.Stop() })
	return fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/freight_b1?sslmode=disable", port)
}

func applyMigrationFiles(ctx context.Context, url, pattern string) error {
	dir := migrationsDir()
	files, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		if err := execSQLFile(ctx, url, file); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
	}
	return nil
}

func execSQL(ctx context.Context, url, rel string) error {
	return execSQLFile(ctx, url, filepath.Join(migrationsDir(), filepath.Base(rel)))
}

func execSQLFile(ctx context.Context, url, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	results, err := conn.PgConn().Exec(ctx, string(content)).ReadAll()
	if err != nil {
		return err
	}
	for _, result := range results {
		if result.Err != nil {
			return result.Err
		}
	}
	return nil
}

func migrationsDir() string {
	return filepath.Clean(filepath.Join("..", "..", "..", "..", "infrastructure", "migrations"))
}

func execAdmin(ctx context.Context, admin, sql string) error {
	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql)
	return err
}

func replaceDB(admin, name string) string {
	cfg, err := pgx.ParseConfig(admin)
	if err != nil {
		return admin
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable", cfg.User, cfg.Password, cfg.Host, cfg.Port, name)
}

func freePort(t *testing.T) uint32 {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return uint32(ln.Addr().(*net.TCPAddr).Port)
}
