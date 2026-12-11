//go:build integration

package writegrant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/document-service/internal/platform/database"
	"github.com/freight-platform/shared-go/writeauthority"
)

func runB1R1(t *testing.T, ctx context.Context, admin, app *pgxpool.Pool) {
	t.Helper()
	base := sampleClaims()
	resetObservedRuntimeRole()
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := Spend(WithVerified(ctx, Verified{Claims: base}), tx)
	if err != nil || replay {
		t.Fatalf("B1R1-001 first spend replay=%t err=%v", replay, err)
	}
	if observedRuntimeRole() != runtimeRole {
		t.Fatalf("B1R1-001 runtime role=%s", observedRuntimeRole())
	}
	var current string
	if err := tx.QueryRow(ctx, `SELECT current_user`).Scan(&current); err != nil {
		t.Fatal(err)
	}
	if current != "document_app" {
		t.Fatalf("B1R1-001 role leaked as %s", current)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if countJTI(t, ctx, admin, base.JWTID) != 1 {
		t.Fatal("B1R1-001 row missing")
	}

	foreignInsertDenied(t, ctx, app, base.TenantID)
	if countVisible(t, ctx, app, base.JWTID, uuid.NewString()) != 0 {
		t.Fatal("B1R1-003 foreign tenant read returned a row")
	}

	idemTenant := uuid.NewString()
	idemCompany := uuid.NewString()
	idemDoc := uuid.NewString()
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		return InsertCreateIdempotency(ctx, tx, idemTenant, idemCompany, "b1r1-key", strings.Repeat("ab", 32), idemDoc, uuid.NewString())
	}); err != nil {
		t.Fatal(err)
	}
	var found bool
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		_, ok, err := ReadCreateIdempotency(ctx, tx, uuid.NewString(), idemCompany, "b1r1-key")
		found = ok
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if found || countIdempotency(t, ctx, app, uuid.NewString()) != 0 {
		t.Fatal("B1R1-005 foreign tenant idempotency read succeeded")
	}

	reusePool(t, ctx, app, base.TenantID)
	atomicSpend(t, ctx, admin, app)
	unsafeRole(t, ctx, admin, app)
	replayBinding(t, ctx, admin, app)
	missingGrant(t, ctx, admin, app)
	retention(t, ctx, admin, app)
	noPoolDeadlock(t, ctx, app)
	roleResetAfterFailure(t, ctx, app)
}

func foreignInsertDenied(t *testing.T, ctx context.Context, app *pgxpool.Pool, ownerTenant string) {
	t.Helper()
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE document_runtime`); err != nil {
		t.Fatal(err)
	}
	var bypass bool
	if err := tx.QueryRow(ctx, `SELECT rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&bypass); err != nil {
		t.Fatal(err)
	}
	if bypass {
		t.Fatal("B1R1-002 runtime role bypasses RLS")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO documents.write_grant_spent (
			jti, iss, aud, operation, tenant_id, company_id, subject_id,
			request_binding_hash, resource_binding_hash, resource_type, expires_at
		) VALUES (
			$1, 'bintrans/api-gateway', 'bintrans/document-service', 'document.create',
			$2, $3, $3, $4, $4, 'parent_resource', now() + interval '1 hour'
		)`, uuid.NewString(), ownerTenant, uuid.NewString(), strings.Repeat("ab", 32))
	if err == nil {
		t.Fatal("B1R1-004 foreign tenant insert was allowed")
	}
}

func countIdempotency(t *testing.T, ctx context.Context, app *pgxpool.Pool, tenant string) int {
	t.Helper()
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE document_runtime`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM documents.document_create_idempotency`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countVisible(t *testing.T, ctx context.Context, app *pgxpool.Pool, jti, tenant string) int {
	t.Helper()
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE document_runtime`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1::uuid`, jti).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func reusePool(t *testing.T, ctx context.Context, app *pgxpool.Pool, tenant string) {
	t.Helper()
	cfg := app.Config().Copy()
	cfg.MaxConns = 1
	database.ConfigurePool(cfg)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	claims := sampleClaims()
	claims.TenantID = tenant
	if err := withTx(ctx, pool, func(tx pgx.Tx) error {
		_, err := Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var user, stored string
	if err := conn.QueryRow(ctx, `SELECT current_user, current_setting('app.tenant_id', true)`).Scan(&user, &stored); err != nil {
		t.Fatal(err)
	}
	if user != "document_app" || strings.TrimSpace(stored) != "" {
		t.Fatalf("B1R1-006 reused user=%s tenant=%q", user, stored)
	}
}

func atomicSpend(t *testing.T, ctx context.Context, admin, app *pgxpool.Pool) {
	t.Helper()
	var claims writeauthority.GrantClaims
	var number string
	t.Run("B1R1-007", func(t *testing.T) {
		claims = sampleClaims()
		number = "B1R1-" + uuid.NewString()[:8]
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := insertDraft(ctx, tx, claims.TenantID, number); err != nil {
			t.Fatal(err)
		}
		if _, err := Spend(WithVerified(ctx, Verified{Claims: claims}), tx); err != nil {
			t.Fatal(err)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if countJTI(t, ctx, admin, claims.JWTID) != 0 || countDocuments(t, ctx, admin, number) != 0 {
			t.Fatal("B1R1-007 rollback left a row")
		}

		claims = sampleClaims()
		number = "B1R1-" + uuid.NewString()[:8]
		if err := withTx(ctx, app, func(tx pgx.Tx) error {
			if err := insertDraft(ctx, tx, claims.TenantID, number); err != nil {
				return err
			}
			var documentID string
			if err := tx.QueryRow(ctx, `SELECT id::text FROM documents.documents WHERE document_number = $1`, number).Scan(&documentID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO documents.document_versions (document_id, version_number) VALUES ($1::uuid, 1)`, documentID); err != nil {
				return err
			}
			replay, err := Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
			if err != nil || replay {
				return fmt.Errorf("spend replay=%t err=%v", replay, err)
			}
			return InsertCreateIdempotency(ctx, tx, claims.TenantID, claims.CompanyID, "atomic-"+number, claims.RequestBindingHash, documentID, claims.JWTID)
		}); err != nil {
			t.Fatal(err)
		}
		if countJTI(t, ctx, admin, claims.JWTID) != 1 || countDocuments(t, ctx, admin, number) != 1 {
			t.Fatal("B1R1-007 commit did not keep both rows")
		}
	})
	if t.Failed() {
		return
	}
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		replay, err := Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
		if err != nil || !replay {
			return fmt.Errorf("B1R1-016 replay=%t err=%v", replay, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if countDocuments(t, ctx, admin, number) != 1 || countJTI(t, ctx, admin, claims.JWTID) != 1 {
		t.Fatal("B1R1-016 replay inserted another row")
	}
}

func unsafeRole(t *testing.T, ctx context.Context, admin, app *pgxpool.Pool) {
	t.Helper()
	claims := sampleClaims()
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
	_ = tx.Rollback(ctx)
	if !errors.Is(err, ErrUnsafeRole) {
		t.Fatalf("B1R1-008 superuser spend err=%v", err)
	}
	if countJTI(t, ctx, admin, claims.JWTID) != 0 {
		t.Fatal("B1R1-008 superuser spend inserted a row")
	}
	if _, err := admin.Exec(ctx, `ALTER ROLE document_runtime BYPASSRLS`); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, `ALTER ROLE document_runtime NOBYPASSRLS`)
	tx, err = app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
	_ = tx.Rollback(ctx)
	if !errors.Is(err, ErrUnsafeRole) {
		t.Fatalf("B1R1-008 bypassrls spend err=%v", err)
	}
}

func replayBinding(t *testing.T, ctx context.Context, admin, app *pgxpool.Pool) {
	t.Helper()
	base := sampleClaims()
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		_, err := Spend(WithVerified(ctx, Verified{Claims: base}), tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	changed := []struct {
		name string
		edit func(*writeauthority.GrantClaims)
	}{
		{"B1R1-009", func(c *writeauthority.GrantClaims) { c.Issuer = "bintrans/shipment-service" }},
		{"B1R1-010", func(c *writeauthority.GrantClaims) { c.CompanyID = uuid.NewString() }},
		{"B1R1-011", func(c *writeauthority.GrantClaims) { c.Subject = uuid.NewString() }},
		{"B1R1-012", func(c *writeauthority.GrantClaims) { c.Operation = writeauthority.OpDocumentCancel }},
		{"B1R1-013", func(c *writeauthority.GrantClaims) {
			id := uuid.NewString()
			c.ResourceID = &id
		}},
	}
	for _, item := range changed {
		item := item
		t.Run(item.name, func(t *testing.T) {
			next := base
			item.edit(&next)
			err := withTx(ctx, app, func(tx pgx.Tx) error {
				_, err := Spend(WithVerified(ctx, Verified{Claims: next}), tx)
				return err
			})
			if !errors.Is(err, ErrConflict) {
				t.Fatalf("%s err=%v", item.name, err)
			}
			if item.name != "B1R1-013" {
				return
			}
			bound := base
			bound.ResourceBinding = map[string]any{"related_entity_id": uuid.NewString()}
			err = withTx(ctx, app, func(tx pgx.Tx) error {
				_, err := Spend(WithVerified(ctx, Verified{Claims: bound}), tx)
				return err
			})
			if !errors.Is(err, ErrConflict) {
				t.Fatalf("B1R1-013 binding err=%v", err)
			}
		})
	}
	if t.Failed() {
		return
	}
	expired := base
	expired.ExpiresAt = base.ExpiresAt + 30
	expiredErr := withTx(ctx, app, func(tx pgx.Tx) error {
		_, err := Spend(WithVerified(ctx, Verified{Claims: expired}), tx)
		return err
	})
	if !errors.Is(expiredErr, ErrConflict) {
		t.Fatalf("B1R1-016 expiration err=%v", expiredErr)
	}
	if countJTI(t, ctx, admin, base.JWTID) != 1 {
		t.Fatal("replay mismatch inserted another ledger row")
	}
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		replay, err := Spend(WithVerified(ctx, Verified{Claims: base}), tx)
		if err != nil || !replay {
			return fmt.Errorf("replay=%t err=%v", replay, err)
		}
		return nil
	}); err != nil {
		t.Fatalf("B1R1-016 %v", err)
	}
}

func missingGrant(t *testing.T, ctx context.Context, admin, app *pgxpool.Pool) {
	t.Helper()
	before := countTable(t, ctx, admin, "documents.documents")
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Spend(ctx, tx)
	_ = tx.Rollback(ctx)
	if !errors.Is(err, ErrMissingGrant) {
		t.Fatalf("B1R1-014 err=%v", err)
	}
	if countTable(t, ctx, admin, "documents.documents") != before {
		t.Fatal("B1R1-014 missing grant wrote a document")
	}
}

func retention(t *testing.T, ctx context.Context, admin, app *pgxpool.Pool) {
	t.Helper()
	expired := sampleClaims()
	expired.ExpiresAt = time.Now().Add(-48 * time.Hour).Unix()
	live := sampleClaims()
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		if _, err := Spend(WithVerified(ctx, Verified{Claims: expired}), tx); err != nil {
			return err
		}
		_, err := Spend(WithVerified(ctx, Verified{Claims: live}), tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := withTx(ctx, app, func(tx pgx.Tx) error {
		removed, _, err := RunRetention(ctx, tx)
		if err != nil {
			return err
		}
		if removed < 1 {
			return fmt.Errorf("removed=%d", removed)
		}
		return nil
	}); err != nil {
		t.Fatalf("B1R1-017 %v", err)
	}
	if countJTI(t, ctx, admin, expired.JWTID) != 0 || countJTI(t, ctx, admin, live.JWTID) != 1 {
		t.Fatal("B1R1-017 retention deleted a live marker or kept an expired one")
	}
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE document_runtime`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM documents.write_grant_spent`); err == nil {
		t.Fatal("B1R1-017 runtime role deleted ledger rows directly")
	}
}

func noPoolDeadlock(t *testing.T, ctx context.Context, app *pgxpool.Pool) {
	t.Helper()
	cfg := app.Config().Copy()
	cfg.MaxConns = 1
	database.ConfigurePool(cfg)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	limited, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	claims := sampleClaims()
	err = withTx(limited, pool, func(tx pgx.Tx) error {
		if err := insertDraft(limited, tx, claims.TenantID, "B1R1-DEADLOCK-"+uuid.NewString()[:8]); err != nil {
			return err
		}
		_, err := Spend(WithVerified(limited, Verified{Claims: claims}), tx)
		return err
	})
	if err != nil {
		t.Fatalf("B1R1-019 %v", err)
	}
}

func roleResetAfterFailure(t *testing.T, ctx context.Context, app *pgxpool.Pool) {
	t.Helper()
	conn, err := app.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	claims := sampleClaims()
	claims.TenantID = "not-a-uuid"
	_, spendErr := Spend(WithVerified(ctx, Verified{Claims: claims}), tx)
	if spendErr == nil {
		t.Fatal("invalid tenant spend succeeded")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var user, tenant string
	if err := conn.QueryRow(ctx, `SELECT current_user, current_setting('app.tenant_id', true)`).Scan(&user, &tenant); err != nil {
		t.Fatal(err)
	}
	if user != "document_app" || strings.TrimSpace(tenant) != "" {
		t.Fatalf("failed spend left user=%s tenant=%q", user, tenant)
	}
}

func insertDraft(ctx context.Context, tx pgx.Tx, tenant, number string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO documents.documents (
			tenant_id, document_number, document_type, document_status, owner_company_id, legal_language
		) VALUES ($1::uuid, $2, 'ETRN', 'DRAFT', $3::uuid, 'ru-RU')`, tenant, number, uuid.NewString())
	return err
}

func countJTI(t *testing.T, ctx context.Context, pool *pgxpool.Pool, jti string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1::uuid`, jti).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countDocuments(t *testing.T, ctx context.Context, pool *pgxpool.Pool, number string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM documents.documents WHERE document_number = $1`, number).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countTable(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
