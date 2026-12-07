package writegrant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/shared-go/writeauthority"
)

// runtimeRoleObserved records the database role used for the latest ledger statement.
// Tests read it after the per-transaction role check. The check itself uses the
// SQL current_user result in local variables and does not read this cell.
var runtimeRoleObserved struct {
	mu   sync.Mutex
	role string
}

func noteRuntimeRole(role string) {
	runtimeRoleObserved.mu.Lock()
	runtimeRoleObserved.role = role
	runtimeRoleObserved.mu.Unlock()
}

func resetObservedRuntimeRole() {
	noteRuntimeRole("")
}

func observedRuntimeRole() string {
	runtimeRoleObserved.mu.Lock()
	defer runtimeRoleObserved.mu.Unlock()
	return runtimeRoleObserved.role
}

// Spend inserts the grant jti in the caller's transaction.
// replay is true only when that jti was already committed with the same authorization tuple.
// A different tuple returns ErrConflict. The unique violation uses a savepoint so
// the business transaction can still roll back or commit.
func Spend(ctx context.Context, tx pgx.Tx) (bool, error) {
	verified, ok := From(ctx)
	if !ok {
		return false, ErrMissingGrant
	}
	var replay bool
	err := withRuntime(ctx, tx, verified.Claims.TenantID, func() error {
		var err error
		replay, err = spendAsRuntime(ctx, tx, verified.Claims)
		return err
	})
	return replay, err
}

func spendAsRuntime(ctx context.Context, tx pgx.Tx, claims writeauthority.GrantClaims) (bool, error) {
	fingerprint, err := bindingFingerprint(claims)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT write_grant_spend`); err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO documents.write_grant_spent (
			jti, iss, aud, operation, tenant_id, company_id, subject_id,
			request_binding_hash, resource_binding_hash, resource_type, resource_id, expires_at
		) VALUES (
			$1::uuid, $2, $3, $4, $5::uuid, $6::uuid, $7::uuid,
			$8, $9, $10, $11::uuid, $12
		)`,
		claims.JWTID,
		claims.Issuer,
		claims.Audience,
		string(claims.Operation),
		claims.TenantID,
		claims.CompanyID,
		claims.Subject,
		claims.RequestBindingHash,
		fingerprint,
		string(claims.ResourceType),
		resourceArg(claims),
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
	matched, found, readErr := storedMatches(ctx, tx, claims)
	if readErr != nil {
		return false, readErr
	}
	if !found || !matched {
		return false, ErrConflict
	}
	return true, nil
}

// AlreadySpent reports a committed jti with the same authorization tuple.
// A visible jti with a different tuple is ErrConflict. A missing table or an
// unsafe role fails closed. A nil pool is not a production ledger.
func AlreadySpent(ctx context.Context, pool *pgxpool.Pool, claims writeauthority.GrantClaims) (bool, error) {
	if pool == nil {
		return false, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer tx.Rollback(ctx)
	var matched bool
	var found bool
	err = withRuntime(ctx, tx, claims.TenantID, func() error {
		var readErr error
		matched, found, readErr = storedMatches(ctx, tx, claims)
		return readErr
	})
	if err != nil {
		if errors.Is(err, ErrUnsafeRole) || errors.Is(err, ErrConflict) {
			return false, err
		}
		return false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !found {
		return false, nil
	}
	if !matched {
		return false, ErrConflict
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return true, nil
}

// RunRetention deletes only expired ledger and idempotency rows.
// It runs as document_runtime. The functions are SECURITY DEFINER and
// still delete only rows past their retention window.
func RunRetention(ctx context.Context, tx pgx.Tx) (int64, int64, error) {
	var grants int64
	var idempotency int64
	err := withRuntime(ctx, tx, "00000000-0000-0000-0000-000000000000", func() error {
		if err := tx.QueryRow(ctx, `SELECT documents.purge_expired_write_grants()`).Scan(&grants); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT documents.purge_document_create_idempotency()`).Scan(&idempotency)
	})
	return grants, idempotency, err
}

type CreateIdempotency struct {
	DocumentID  string
	Fingerprint string
	JTI         string
}

func ReadCreateIdempotency(ctx context.Context, tx pgx.Tx, tenantID, companyID, key string) (CreateIdempotency, bool, error) {
	var row CreateIdempotency
	var found bool
	err := withRuntime(ctx, tx, tenantID, func() error {
		scanErr := tx.QueryRow(ctx, `
			SELECT document_id::text, rtrim(request_fingerprint), jti::text
			FROM documents.document_create_idempotency
			WHERE tenant_id = $1::uuid AND company_id = $2::uuid AND idempotency_key = $3`,
			tenantID, companyID, key).Scan(&row.DocumentID, &row.Fingerprint, &row.JTI)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return nil
		}
		if scanErr != nil {
			return scanErr
		}
		found = true
		return nil
	})
	if err != nil {
		return CreateIdempotency{}, false, err
	}
	return row, found, nil
}

func InsertCreateIdempotency(ctx context.Context, tx pgx.Tx, tenantID, companyID, key, fingerprint, documentID, jti string) error {
	return withRuntime(ctx, tx, tenantID, func() error {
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
	})
}

func withRuntime(ctx context.Context, tx pgx.Tx, tenantID string, fn func() error) error {
	if err := useRuntime(ctx, tx, tenantID); err != nil {
		_ = clearRuntime(ctx, tx)
		return err
	}
	err := fn()
	if resetErr := clearRuntime(ctx, tx); resetErr != nil && err == nil {
		return resetErr
	}
	return err
}

func useRuntime(ctx context.Context, tx pgx.Tx, tenantID string) error {
	var sessionName string
	var sessionSuper, sessionBypass bool
	if err := tx.QueryRow(ctx, `
		SELECT rolname, rolsuper, rolbypassrls
		FROM pg_roles
		WHERE rolname = session_user`).Scan(&sessionName, &sessionSuper, &sessionBypass); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if sessionSuper || sessionBypass {
		return ErrUnsafeRole
	}
	var roleSuper, roleBypass, roleLogin bool
	err := tx.QueryRow(ctx, `
		SELECT rolsuper, rolbypassrls, rolcanlogin
		FROM pg_roles
		WHERE rolname = $1`, runtimeRole).Scan(&roleSuper, &roleBypass, &roleLogin)
	if errors.Is(err, pgx.ErrNoRows) || roleSuper || roleBypass || roleLogin {
		return ErrUnsafeRole
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var safe bool
	if err := tx.QueryRow(ctx, `
		SELECT
			has_table_privilege($1, 'documents.write_grant_spent', 'INSERT')
			AND has_table_privilege($1, 'documents.write_grant_spent', 'SELECT')
			AND NOT has_table_privilege($1, 'documents.write_grant_spent', 'UPDATE')
			AND NOT has_table_privilege($1, 'documents.write_grant_spent', 'DELETE')
			AND has_table_privilege($1, 'documents.document_create_idempotency', 'INSERT')
			AND has_table_privilege($1, 'documents.document_create_idempotency', 'SELECT')
			AND NOT has_table_privilege($1, 'documents.document_create_idempotency', 'UPDATE')
			AND NOT has_table_privilege($1, 'documents.document_create_idempotency', 'DELETE')
			AND NOT has_table_privilege($1, 'documents.documents', 'INSERT')
			AND NOT has_table_privilege($1, 'documents.documents', 'UPDATE')
			AND NOT has_table_privilege($1, 'documents.documents', 'DELETE')
			AND NOT has_table_privilege($1, 'documents.document_versions', 'INSERT')
			AND NOT has_table_privilege($1, 'documents.document_files', 'INSERT')
			AND NOT has_table_privilege($1, 'documents.document_attachments', 'INSERT')
			AND NOT has_table_privilege($1, 'documents.pod_delivery_action_upload_intent', 'INSERT')
			AND NOT has_table_privilege($1, 'documents.pod_delivery_action_evidence', 'INSERT')
			AND has_schema_privilege($1, 'documents', 'USAGE')
			AND EXISTS (
				SELECT 1 FROM pg_class AS rel
				JOIN pg_namespace AS ns ON ns.oid = rel.relnamespace
				WHERE ns.nspname = 'documents' AND rel.relname = 'write_grant_spent'
				  AND rel.relrowsecurity AND rel.relforcerowsecurity
			)
			AND EXISTS (
				SELECT 1 FROM pg_class AS rel
				JOIN pg_namespace AS ns ON ns.oid = rel.relnamespace
				WHERE ns.nspname = 'documents' AND rel.relname = 'document_create_idempotency'
				  AND rel.relrowsecurity AND rel.relforcerowsecurity
			)
			AND NOT EXISTS (
				SELECT 1
				FROM pg_class AS rel
				JOIN pg_namespace AS ns ON ns.oid = rel.relnamespace
				CROSS JOIN LATERAL aclexplode(rel.relacl) AS acl
				WHERE ns.nspname = 'documents'
				  AND rel.relname IN ('write_grant_spent', 'document_create_idempotency')
				  AND acl.grantee = 0
			)`, runtimeRole).Scan(&safe); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !safe {
		return ErrUnsafeRole
	}
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+runtimeRole); err != nil {
		return ErrUnsafeRole
	}
	var current string
	var currentSuper, currentBypass bool
	if err := tx.QueryRow(ctx, `
		SELECT rolname, rolsuper, rolbypassrls
		FROM pg_roles
		WHERE rolname = current_user`).Scan(&current, &currentSuper, &currentBypass); err != nil {
		_, _ = tx.Exec(ctx, `RESET ROLE`)
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if current != runtimeRole || currentSuper || currentBypass {
		_, _ = tx.Exec(ctx, `RESET ROLE`)
		return ErrUnsafeRole
	}
	noteRuntimeRole(current)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantID); err != nil {
		_, _ = tx.Exec(ctx, `RESET ROLE`)
		return err
	}
	return nil
}

func clearRuntime(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `RESET ROLE`)
	return err
}

func storedMatches(ctx context.Context, tx pgx.Tx, claims writeauthority.GrantClaims) (bool, bool, error) {
	fingerprint, err := bindingFingerprint(claims)
	if err != nil {
		return false, false, err
	}
	var iss, aud, operation, tenantID, companyID, subjectID, hash, resourceType, binding string
	var resourceID *string
	var expires time.Time
	err = tx.QueryRow(ctx, `
		SELECT iss, aud, operation, tenant_id::text, company_id::text, subject_id::text,
			rtrim(request_binding_hash), resource_type, resource_id::text, expires_at,
			rtrim(resource_binding_hash)
		FROM documents.write_grant_spent
		WHERE jti = $1::uuid`, claims.JWTID).Scan(
		&iss, &aud, &operation, &tenantID, &companyID, &subjectID,
		&hash, &resourceType, &resourceID, &expires, &binding,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	wantResource := resourceText(claims)
	gotResource := ""
	if resourceID != nil {
		gotResource = strings.TrimSpace(*resourceID)
	}
	matched := iss == claims.Issuer &&
		aud == claims.Audience &&
		operation == string(claims.Operation) &&
		tenantID == claims.TenantID &&
		companyID == claims.CompanyID &&
		subjectID == claims.Subject &&
		hash == claims.RequestBindingHash &&
		resourceType == string(claims.ResourceType) &&
		gotResource == wantResource &&
		binding == fingerprint &&
		expires.UTC().Unix() == claims.ExpiresAt
	return matched, true, nil
}

func bindingFingerprint(claims writeauthority.GrantClaims) (string, error) {
	binding := claims.ResourceBinding
	if binding == nil {
		binding = map[string]any{}
	}
	raw, err := writeauthority.CanonicalJSONValue(map[string]any{
		"act_kind":         claims.ActKind,
		"act_service":      claims.ActService,
		"iat":              json.Number(strconv.FormatInt(claims.IssuedAt, 10)),
		"kid":              claims.KeyID,
		"resource_binding": binding,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func resourceArg(claims writeauthority.GrantClaims) any {
	if text := resourceText(claims); text != "" {
		return text
	}
	return nil
}

func resourceText(claims writeauthority.GrantClaims) string {
	if claims.ResourceID == nil {
		return ""
	}
	return strings.TrimSpace(*claims.ResourceID)
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
