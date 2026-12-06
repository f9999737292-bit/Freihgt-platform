package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/platform/storage"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/writeauthority"
)

func requireProtectedOperation(ctx context.Context, op writeauthority.Operation) error {
	if !writegrant.Protected(ctx) {
		return nil
	}
	verified, ok := writegrant.From(ctx)
	if !ok || verified.Claims.Operation != op {
		return apperrors.Forbidden("document write authority is unavailable")
	}
	return nil
}

func guardDocumentCreate(ctx context.Context, in domain.CreateDocumentInput) error {
	verified, ok := writegrant.From(ctx)
	if !ok {
		if writegrant.Protected(ctx) {
			return apperrors.Forbidden("document write authority is unavailable")
		}
		return nil
	}
	if verified.Claims.Operation != writeauthority.OpDocumentCreate {
		return apperrors.Forbidden("document write operation is not authorized")
	}
	if in.TenantID.String() != verified.Claims.TenantID || in.OwnerCompanyID.String() != verified.Claims.CompanyID {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	if in.RelatedEntityType == nil || *in.RelatedEntityType != domain.RelatedEntityTypeShipment || in.RelatedEntityID == nil {
		return apperrors.Forbidden("document create requires a shipment parent")
	}
	if in.RelatedEntityID.String() != writegrant.Pin(verified.Claims, writeauthority.PinRelatedEntityID) {
		return apperrors.Forbidden("document write resource is not authorized")
	}
	if writegrant.Pin(verified.Claims, writeauthority.PinOwnerCompanyID) != verified.Claims.CompanyID {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	return nil
}

// guardProtectedOwnership applies the ownership proof matrix to a mutation that
// already carries a verified grant. A grant is not a substitute for the current
// server status. Callers without a grant keep the legacy checks.
func guardProtectedOwnership(ctx context.Context, operation writeauthority.Operation, status string, hasVersion bool) error {
	if !writegrant.Present(ctx) {
		return nil
	}
	if domain.AllowOwnershipState(string(operation), status, hasVersion) {
		return nil
	}
	return apperrors.Conflict("document status does not allow this operation", map[string]any{"document_status": status})
}

func guardDocumentCompany(ctx context.Context, op writeauthority.Operation, documentID, tenantID, ownerCompanyID uuid.UUID) error {
	verified, ok := writegrant.From(ctx)
	if !ok {
		if writegrant.Protected(ctx) {
			return apperrors.Forbidden("document write authority is unavailable")
		}
		return nil
	}
	if verified.Claims.Operation != op || verified.Claims.TenantID != tenantID.String() || verified.Claims.CompanyID != ownerCompanyID.String() {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	if verified.Claims.ResourceID == nil || *verified.Claims.ResourceID != documentID.String() {
		return apperrors.Forbidden("document write resource is not authorized")
	}
	return nil
}

func verifyStoredObject(ctx context.Context, store storage.ObjectStore, objectKey string, checksum *string, size *int64) error {
	verified, ok := writegrant.From(ctx)
	if !ok || verified.Claims.Operation != writeauthority.OpDocumentFileUpload {
		return nil
	}
	if verified.Replay {
		return nil
	}
	if store == nil {
		return apperrors.Forbidden("actual file bytes are not available")
	}
	body, err := store.Get(ctx, objectKey)
	if err != nil {
		return apperrors.Validation("stored object is not available", map[string]any{"field": "object_key"})
	}
	defer body.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, body)
	if err != nil {
		return apperrors.Validation("stored object is not available", map[string]any{"field": "object_key"})
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	expected := writegrant.Pin(verified.Claims, writeauthority.PinContentSHA256)
	if expected == "" || !equalHex(sum, expected) {
		return apperrors.Validation("actual file checksum does not match", map[string]any{"field": "checksum_sha256"})
	}
	if checksum != nil && *checksum != "" && !equalHex(sum, *checksum) {
		return apperrors.Validation("actual file checksum does not match", map[string]any{"field": "checksum_sha256"})
	}
	sizePin := writegrant.Pin(verified.Claims, writeauthority.PinByteSize)
	if sizePin == "" || sizePin != itoa64(n) {
		return apperrors.Validation("actual file size does not match", map[string]any{"field": "file_size_bytes"})
	}
	if size != nil && *size != n {
		return apperrors.Validation("actual file size does not match", map[string]any{"field": "file_size_bytes"})
	}
	return nil
}

func equalHex(left, right string) bool {
	return len(left) == len(right) && equalFold(left, right)
}

func equalFold(left, right string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := 0; i < len(left); i++ {
		a, b := left[i], right[i]
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 20)
	for n > 0 {
		digits = append(digits, byte('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}
