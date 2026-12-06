package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/writeauthority"
)

func mapGrantErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, writegrant.ErrConflict) {
		return apperrors.Conflict("write grant request binding conflict", nil)
	}
	if errors.Is(err, writegrant.ErrMissingGrant) || errors.Is(err, writegrant.ErrUnsafeRole) || errors.Is(err, writegrant.ErrUnavailable) {
		return apperrors.Forbidden("document write authority is unavailable")
	}
	return mapDBError(err)
}

func (r *DocumentRepository) createDocumentWithGrant(ctx context.Context, in domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
	verified, ok := writegrant.From(ctx)
	if !ok || verified.Claims.Operation != writeauthority.OpDocumentCreate {
		return nil, nil, apperrors.Forbidden("document write operation is not authorized")
	}
	if in.TenantID.String() != verified.Claims.TenantID || in.OwnerCompanyID.String() != verified.Claims.CompanyID {
		return nil, nil, apperrors.Forbidden("document write subject is not authorized")
	}
	if verified.IdempotencyKey == "" {
		return nil, nil, apperrors.Validation("idempotency key is required", map[string]any{"field": "Idempotency-Key"})
	}
	doc, version, err := r.insertGrantedDocument(ctx, in, verified)
	if errors.Is(err, writegrant.ErrConflict) {
		return r.reuseCreateIdempotency(ctx, in, verified)
	}
	return doc, version, err
}

func (r *DocumentRepository) insertGrantedDocument(ctx context.Context, in domain.CreateDocumentInput, verified writegrant.Verified) (*domain.Document, *domain.DocumentVersion, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	defer tx.Rollback(ctx)

	replay, err := writegrant.Spend(ctx, tx)
	if err != nil {
		return nil, nil, mapGrantErr(err)
	}
	existing, found, err := writegrant.ReadCreateIdempotency(ctx, tx, verified.Claims.TenantID, verified.Claims.CompanyID, verified.IdempotencyKey)
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	if found {
		if existing.Fingerprint != verified.Claims.RequestBindingHash {
			return nil, nil, writegrant.ErrConflict
		}
		doc, err := loadDocumentTx(ctx, tx, existing.DocumentID, verified.Claims.TenantID)
		if err != nil {
			return nil, nil, err
		}
		if replay {
			return doc, nil, nil
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, mapDBError(err)
		}
		return doc, nil, nil
	}
	if replay {
		return nil, nil, apperrors.Conflict("write grant already spent", nil)
	}

	const docQuery = `
		INSERT INTO documents.documents (
			tenant_id, document_number, document_type, document_status,
			owner_company_id, related_entity_type, related_entity_id, legal_language
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, tenant_id, document_number, document_type, document_status,
			owner_company_id, related_entity_type, related_entity_id, legal_language,
			created_at, updated_at, version`
	createdDoc, err := scanDocument(tx.QueryRow(ctx, docQuery,
		in.TenantID,
		strings.TrimSpace(in.DocumentNumber),
		strings.TrimSpace(in.DocumentType),
		domain.DocumentStatusDraft,
		in.OwnerCompanyID,
		optionalString(in.RelatedEntityType),
		optionalUUID(in.RelatedEntityID),
		domain.NormalizeLegalLanguage(in.LegalLanguage),
	))
	if err != nil {
		return nil, nil, err
	}
	const versionQuery = `
		INSERT INTO documents.document_versions (document_id, version_number, payload_json)
		VALUES ($1, 1, $2)
		RETURNING id, document_id, version_number, payload_json, payload_xml_path, pdf_file_path, created_at`
	createdVersion, err := scanDocumentVersion(tx.QueryRow(ctx, versionQuery, createdDoc.ID, payloadJSONArg(in.PayloadJSON)))
	if err != nil {
		return nil, nil, err
	}
	if err := writegrant.InsertCreateIdempotency(ctx, tx, verified.Claims.TenantID, verified.Claims.CompanyID, verified.IdempotencyKey, verified.Claims.RequestBindingHash, createdDoc.ID.String(), verified.Claims.JWTID); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, mapDBError(err)
	}
	return createdDoc, createdVersion, nil
}

func (r *DocumentRepository) reuseCreateIdempotency(ctx context.Context, in domain.CreateDocumentInput, verified writegrant.Verified) (*domain.Document, *domain.DocumentVersion, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	defer tx.Rollback(ctx)
	existing, found, err := writegrant.ReadCreateIdempotency(ctx, tx, verified.Claims.TenantID, verified.Claims.CompanyID, verified.IdempotencyKey)
	if err != nil {
		return nil, nil, mapDBError(err)
	}
	if !found || existing.Fingerprint != verified.Claims.RequestBindingHash {
		return nil, nil, apperrors.Conflict("idempotency key was used for a different request", nil)
	}
	if _, err := writegrant.Spend(ctx, tx); err != nil {
		return nil, nil, mapGrantErr(err)
	}
	doc, err := loadDocumentTx(ctx, tx, existing.DocumentID, verified.Claims.TenantID)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, mapDBError(err)
	}
	_ = in
	return doc, nil, nil
}

// rejectProtectedDocumentState locks the live document row and applies the same
// status matrix as the ownership proof. The caller must not commit when it fails,
// so a rejected mutation does not keep a grant spend.
func rejectProtectedDocumentState(ctx context.Context, tx pgx.Tx, operation string, documentID uuid.UUID, tenantID, companyID string, versionID *uuid.UUID) error {
	const query = `
		SELECT document_status, owner_company_id::text
		FROM documents.documents
		WHERE id = $1 AND tenant_id = $2::uuid AND deleted_at IS NULL
		FOR UPDATE`
	var status, owner string
	err := tx.QueryRow(ctx, query, documentID, tenantID).Scan(&status, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.NotFound("document not found")
	}
	if err != nil {
		return mapDBError(err)
	}
	if owner != companyID {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	hasVersion := false
	if writeauthority.Operation(operation) == writeauthority.OpDocumentReadyForSigning {
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM documents.document_versions WHERE document_id = $1
			)`, documentID).Scan(&hasVersion); err != nil {
			return mapDBError(err)
		}
	}
	if !domain.AllowOwnershipState(operation, status, hasVersion) {
		return apperrors.Conflict("document status does not allow this operation", map[string]any{"document_status": status})
	}
	if versionID == nil {
		return nil
	}
	var belongs bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM documents.document_versions WHERE id = $1 AND document_id = $2
		)`, *versionID, documentID).Scan(&belongs); err != nil {
		return mapDBError(err)
	}
	if !belongs {
		return apperrors.NotFound("document_version_id not found for document")
	}
	return nil
}

func loadDocumentTx(ctx context.Context, tx pgx.Tx, documentID, tenantID string) (*domain.Document, error) {
	const query = `
		SELECT id, tenant_id, document_number, document_type, document_status,
			owner_company_id, related_entity_type, related_entity_id, legal_language,
			created_at, updated_at, version
		FROM documents.documents
		WHERE id = $1::uuid AND tenant_id = $2::uuid AND deleted_at IS NULL`
	doc, err := scanDocument(tx.QueryRow(ctx, query, documentID, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.NotFound("document not found")
	}
	return doc, err
}

func (r *DocumentRepository) addFileWithGrant(ctx context.Context, documentID uuid.UUID, in domain.CreateDocumentFileInput) (*domain.DocumentFile, error) {
	verified, ok := writegrant.From(ctx)
	if !ok || verified.Claims.Operation != writeauthority.OpDocumentFileUpload {
		return nil, apperrors.Forbidden("document write operation is not authorized")
	}
	if verified.Claims.ResourceID == nil || *verified.Claims.ResourceID != documentID.String() {
		return nil, apperrors.Forbidden("document write resource is not authorized")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer tx.Rollback(ctx)
	replay, err := writegrant.Spend(ctx, tx)
	if err != nil {
		return nil, mapGrantErr(err)
	}
	if replay {
		file, err := findFileByChecksum(ctx, tx, documentID, in.ChecksumSHA256)
		if err != nil {
			return nil, err
		}
		return file, nil
	}
	versionID := in.DocumentVersionID
	if err := rejectProtectedDocumentState(ctx, tx, string(verified.Claims.Operation), documentID, verified.Claims.TenantID, verified.Claims.CompanyID, &versionID); err != nil {
		return nil, err
	}
	const query = `
		INSERT INTO documents.document_files (
			document_id, document_version_id, file_type, storage_provider,
			bucket_name, object_key, file_name, mime_type, file_size_bytes, checksum_sha256
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, document_id, document_version_id, file_type, storage_provider,
			bucket_name, object_key, file_name, mime_type, file_size_bytes, checksum_sha256, created_at`
	file, err := scanDocumentFile(tx.QueryRow(ctx, query,
		documentID,
		in.DocumentVersionID,
		strings.TrimSpace(in.FileType),
		domain.NormalizeStorageProvider(in.StorageProvider),
		optionalString(in.BucketName),
		strings.TrimSpace(in.ObjectKey),
		optionalString(in.FileName),
		optionalString(in.MimeType),
		optionalInt64(in.FileSizeBytes),
		optionalString(in.ChecksumSHA256),
	))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError(err)
	}
	return file, nil
}

func findFileByChecksum(ctx context.Context, tx pgx.Tx, documentID uuid.UUID, checksum *string) (*domain.DocumentFile, error) {
	if checksum == nil || strings.TrimSpace(*checksum) == "" {
		return nil, apperrors.Conflict("write grant already spent", nil)
	}
	const query = `
		SELECT id, document_id, document_version_id, file_type, storage_provider,
			bucket_name, object_key, file_name, mime_type, file_size_bytes, checksum_sha256, created_at
		FROM documents.document_files
		WHERE document_id = $1 AND checksum_sha256 = $2
		ORDER BY created_at DESC
		LIMIT 1`
	file, err := scanDocumentFile(tx.QueryRow(ctx, query, documentID, strings.TrimSpace(*checksum)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.Conflict("write grant already spent", nil)
	}
	return file, err
}

func (r *DocumentRepository) updateStatusWithGrant(ctx context.Context, id, tenantID uuid.UUID, status string, expectedVersion int) (*domain.Document, error) {
	verified, ok := writegrant.From(ctx)
	if !ok {
		return nil, apperrors.Forbidden("document write operation is not authorized")
	}
	switch verified.Claims.Operation {
	case writeauthority.OpDocumentReadyForSigning, writeauthority.OpDocumentCancel, writeauthority.OpDocumentArchive:
	default:
		return nil, apperrors.Forbidden("document write operation is not authorized")
	}
	if verified.Claims.ResourceID == nil || *verified.Claims.ResourceID != id.String() || verified.Claims.TenantID != tenantID.String() {
		return nil, apperrors.Forbidden("document write resource is not authorized")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer tx.Rollback(ctx)
	replay, err := writegrant.Spend(ctx, tx)
	if err != nil {
		return nil, mapGrantErr(err)
	}
	if replay {
		return loadDocumentTx(ctx, tx, id.String(), tenantID.String())
	}
	if err := rejectProtectedDocumentState(ctx, tx, string(verified.Claims.Operation), id, verified.Claims.TenantID, verified.Claims.CompanyID, nil); err != nil {
		return nil, err
	}
	const query = `
		UPDATE documents.documents
		SET document_status = $1, version = version + 1, updated_at = now()
		WHERE id = $2 AND tenant_id = $3 AND deleted_at IS NULL AND version = $4
		RETURNING id, tenant_id, document_number, document_type, document_status,
			owner_company_id, related_entity_type, related_entity_id, legal_language,
			created_at, updated_at, version`
	doc, err := scanDocumentUpdate(tx.QueryRow(ctx, query, status, id, tenantID, expectedVersion))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError(err)
	}
	return doc, nil
}
