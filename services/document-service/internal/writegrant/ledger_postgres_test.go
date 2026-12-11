//go:build integration

package writegrant

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/document-service/internal/platform/database"
	"github.com/freight-platform/document-service/internal/securityacceptance"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestGRANT012DurableReplayAndMigrationChain(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	url := startIsolatedPostgres(t, ctx)
	if err := applyMigrationFiles(ctx, url, "*.up.sql"); err != nil {
		t.Fatalf("105 to 107 up: %v", err)
	}
	if err := createDocumentApp(ctx, url); err != nil {
		t.Fatal(err)
	}
	appURL := applicationURL(url)

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	pool, err := openObservedPool(ctx, appURL)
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
	restarted, err := openObservedPool(ctx, appURL)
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
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, claims.JWTID).Scan(&n); err != nil {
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
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, other.JWTID).Scan(&n); err != nil {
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
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, rolled.JWTID).Scan(&n); err != nil {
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
	if err := admin.QueryRow(ctx, `SELECT document_id::text FROM documents.document_create_idempotency WHERE idempotency_key = 'same-key'`).Scan(&storedDoc); err != nil {
		t.Fatal(err)
	}
	if storedDoc != documentA {
		t.Fatalf("document=%s", storedDoc)
	}

	if err := withTx(ctx, restarted, func(tx pgx.Tx) error {
		_, _, err := RunRetention(ctx, tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1`, claims.JWTID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("live replay marker removed, rows=%d", n)
	}
	runB1R1(t, ctx, admin, restarted)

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

func openObservedPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	database.ConfigurePool(cfg)
	return pgxpool.NewWithConfig(ctx, cfg)
}

func applicationURL(admin string) string {
	cfg, err := pgx.ParseConfig(admin)
	if err != nil {
		return admin
	}
	return fmt.Sprintf("postgres://document_app:document_app@%s:%d/%s?sslmode=disable", loopbackHost(cfg.Host), cfg.Port, cfg.Database)
}

func createDocumentApp(ctx context.Context, adminURL string) error {
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	results, err := conn.PgConn().Exec(ctx, `
		CREATE ROLE document_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD 'document_app';
		GRANT document_runtime TO document_app;
		GRANT USAGE ON SCHEMA documents TO document_app;
		GRANT SELECT, INSERT, UPDATE ON
			documents.documents,
			documents.document_versions,
			documents.document_files,
			documents.document_attachments,
			documents.pod_delivery_action_upload_intent,
			documents.pod_delivery_action_evidence
		TO document_app`).ReadAll()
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
	owned, err := securityacceptance.CreateOwnedDatabase(ctx)
	if err != nil {
		t.Fatalf("external postgres contract: %v", err)
	}
	t.Log("EXTERNAL_POSTGRES_MODE=ENFORCED")
	t.Log("EMBEDDED_POSTGRES_FALLBACK=REJECTED")
	t.Log("ASSIGNED_POSTGRES_CLUSTER=" + owned.Cluster)
	t.Log("ASSIGNED_POSTGRES_ENDPOINT=" + owned.Endpoint)
	t.Cleanup(func() {
		if err := owned.Cleanup(context.Background()); err != nil {
			t.Errorf("owned database cleanup: %v", err)
			return
		}
		t.Log("OWNED_DATABASE_CLEANUP=SUCCESS")
	})
	return owned.URL
}

func loopbackHost(host string) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return "[" + host + "]"
	}
	return host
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
