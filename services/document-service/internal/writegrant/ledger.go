package writegrant

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/shared-go/writeauthority"
)

// Spend inserts the grant jti in the caller's transaction.
// replay is true when that jti was already committed with the same request hash.
// A different hash returns ErrConflict. The unique violation uses a savepoint so
// the business transaction can still roll back or commit.
func Spend(ctx context.Context, tx pgx.Tx) (bool, error) {
	verified, ok := From(ctx)
	if !ok {
		return false, nil
	}
	claims := verified.Claims
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, claims.TenantID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT write_grant_spend`); err != nil {
		return false, err
	}
	var resourceID any
	if claims.ResourceID != nil && *claims.ResourceID != "" {
		resourceID = *claims.ResourceID
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO documents.write_grant_spent (
			jti, iss, aud, operation, tenant_id, company_id, subject_id,
			request_binding_hash, resource_type, resource_id, expires_at
		) VALUES (
			$1::uuid, $2, $3, $4, $5::uuid, $6::uuid, $7::uuid,
			$8, $9, $10::uuid, $11
		)`,
		claims.JWTID,
		claims.Issuer,
		claims.Audience,
		string(claims.Operation),
		claims.TenantID,
		claims.CompanyID,
		claims.Subject,
		claims.RequestBindingHash,
		string(claims.ResourceType),
		resourceID,
		time.Unix(claims.ExpiresAt, 0).UTC(),
	)
	if err == nil {
		_, releaseErr := tx.Exec(ctx, `RELEASE SAVEPOINT write_grant_spend`)
		return false, releaseErr
	}
	if _, rollbackErr := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT write_grant_spend`); rollbackErr != nil {
		return false, rollbackErr
	}
	if !isUnique(err) {
		return false, err
	}
	var tenantID string
	var stored string
	scanErr := tx.QueryRow(ctx, `
		SELECT tenant_id::text, request_binding_hash
		FROM documents.write_grant_spent
		WHERE jti = $1::uuid`, claims.JWTID).Scan(&tenantID, &stored)
	if scanErr != nil {
		return false, scanErr
	}
	if tenantID != claims.TenantID || stored != claims.RequestBindingHash {
		return false, ErrConflict
	}
	return true, nil
}

// AlreadySpent reports a committed jti. A missing table fails closed.
func AlreadySpent(ctx context.Context, pool *pgxpool.Pool, claims writeauthority.GrantClaims) (bool, error) {
	if pool == nil {
		return false, nil
	}
	var tenantID string
	var stored string
	err := pool.QueryRow(ctx, `
		SELECT tenant_id::text, request_binding_hash
		FROM documents.write_grant_spent
		WHERE jti = $1::uuid`, claims.JWTID).Scan(&tenantID, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if tenantID != claims.TenantID || stored != claims.RequestBindingHash {
		return false, ErrConflict
	}
	return true, nil
}

type CreateIdempotency struct {
	DocumentID  string
	Fingerprint string
	JTI         string
}

func ReadCreateIdempotency(ctx context.Context, tx pgx.Tx, tenantID, companyID, key string) (CreateIdempotency, bool, error) {
	var row CreateIdempotency
	err := tx.QueryRow(ctx, `
		SELECT document_id::text, request_fingerprint, jti::text
		FROM documents.document_create_idempotency
		WHERE tenant_id = $1::uuid AND company_id = $2::uuid AND idempotency_key = $3`,
		tenantID, companyID, key).Scan(&row.DocumentID, &row.Fingerprint, &row.JTI)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreateIdempotency{}, false, nil
	}
	if err != nil {
		return CreateIdempotency{}, false, err
	}
	return row, true, nil
}

func InsertCreateIdempotency(ctx context.Context, tx pgx.Tx, tenantID, companyID, key, fingerprint, documentID, jti string) error {
	if _, err := tx.Exec(ctx, `SAVEPOINT document_create_idempotency`); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO documents.document_create_idempotency (
			tenant_id, company_id, idempotency_key, request_fingerprint, document_id, jti
		) VALUES ($1::uuid, $2::uuid, $3, $4, $5::uuid, $6::uuid)`,
		tenantID, companyID, key, fingerprint, documentID, jti)
	if err == nil {
		_, releaseErr := tx.Exec(ctx, `RELEASE SAVEPOINT document_create_idempotency`)
		return releaseErr
	}
	if _, rollbackErr := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT document_create_idempotency`); rollbackErr != nil {
		return rollbackErr
	}
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
