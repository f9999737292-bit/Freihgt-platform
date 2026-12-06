package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/shared-go/writeauthority"
)

// ErrOwnershipDenied is the single denial for a missing, foreign, deleted, or
// ineligible resource. Callers must not turn it into a distinct not-found.
var ErrOwnershipDenied = errors.New("document resource authority denied")

// ErrOwnershipUnavailable means the proof could not be read. It is not a denial
// and it is not permission to write.
var ErrOwnershipUnavailable = errors.New("document resource authority is unavailable")

// OwnershipRequest is the gateway-supplied proof query. TenantID is the verified
// gateway tenant, not a client body field. Identifiers are checked against rows.
type OwnershipRequest struct {
	TenantID          uuid.UUID
	CompanyID         uuid.UUID
	DocumentID        uuid.UUID
	Operation         string
	AttachmentID      *uuid.UUID
	DocumentVersionID *uuid.UUID
	ShipmentID        *uuid.UUID
}

// OwnershipProof is the read-only fact set Agent A compares before minting a grant.
// It contains no document body, file bytes, names, or storage keys.
type OwnershipProof struct {
	Authority         string `json:"authority"`
	DocumentID        string `json:"document_id"`
	TenantID          string `json:"tenant_id"`
	OwnerCompanyID    string `json:"owner_company_id"`
	DocumentStatus    string `json:"document_status"`
	DocumentVersion   int    `json:"document_version"`
	RelatedEntityType string `json:"related_entity_type"`
	RelatedEntityID   string `json:"related_entity_id"`
	ShipmentID        string `json:"shipment_id,omitempty"`
	Operation         string `json:"operation"`
	AttachmentID      string `json:"attachment_id,omitempty"`
	AttachmentStatus  string `json:"attachment_status,omitempty"`
}

type attachmentLookup interface {
	Get(ctx context.Context, tenantID, documentID, attachmentID uuid.UUID) (*domain.Attachment, error)
}

// UseAttachmentLookup supplies the read used to bind an attachment to its document.
func (s *DocumentService) UseAttachmentLookup(lookup attachmentLookup) {
	if s != nil {
		s.attachments = lookup
	}
}

// ProveWriteOwnership reads server rows for one of the six non-create operations.
// It does not insert, update, or delete.
func (s *DocumentService) ProveWriteOwnership(ctx context.Context, req OwnershipRequest) (OwnershipProof, error) {
	if s == nil || s.documents == nil {
		return OwnershipProof{}, ErrOwnershipUnavailable
	}
	if !ownershipOperation(req.Operation) || req.TenantID == uuid.Nil || req.CompanyID == uuid.Nil || req.DocumentID == uuid.Nil {
		return OwnershipProof{}, ErrOwnershipDenied
	}
	finalize := req.Operation == string(writeauthority.OpDocumentAttachmentFinalize)
	if finalize {
		if req.AttachmentID == nil || *req.AttachmentID == uuid.Nil || s.attachments == nil {
			if s.attachments == nil && req.AttachmentID != nil && *req.AttachmentID != uuid.Nil {
				return OwnershipProof{}, ErrOwnershipUnavailable
			}
			return OwnershipProof{}, ErrOwnershipDenied
		}
	} else if req.AttachmentID != nil {
		return OwnershipProof{}, ErrOwnershipDenied
	}

	doc, err := s.documents.GetByIDAndTenant(ctx, req.DocumentID, req.TenantID)
	if err != nil {
		if isOwnershipNotFound(err) {
			return OwnershipProof{}, ErrOwnershipDenied
		}
		return OwnershipProof{}, ErrOwnershipUnavailable
	}
	if doc == nil || doc.ID != req.DocumentID || doc.TenantID != req.TenantID || doc.OwnerCompanyID != req.CompanyID {
		return OwnershipProof{}, ErrOwnershipDenied
	}
	if req.DocumentVersionID != nil {
		ok, err := s.documents.VersionBelongsToDocument(ctx, *req.DocumentVersionID, req.DocumentID)
		if err != nil {
			return OwnershipProof{}, ErrOwnershipUnavailable
		}
		if !ok {
			return OwnershipProof{}, ErrOwnershipDenied
		}
	}

	hasVersion := true
	if req.Operation == string(writeauthority.OpDocumentReadyForSigning) {
		hasVersion, err = s.documents.HasVersions(ctx, req.DocumentID)
		if err != nil {
			return OwnershipProof{}, ErrOwnershipUnavailable
		}
	}
	if !domain.AllowOwnershipState(req.Operation, doc.DocumentStatus, hasVersion) {
		return OwnershipProof{}, ErrOwnershipDenied
	}

	proof := OwnershipProof{
		Authority:       "document_owner",
		DocumentID:      doc.ID.String(),
		TenantID:        doc.TenantID.String(),
		OwnerCompanyID:  doc.OwnerCompanyID.String(),
		DocumentStatus:  doc.DocumentStatus,
		DocumentVersion: doc.Version,
		Operation:       req.Operation,
	}
	if doc.RelatedEntityType != nil {
		proof.RelatedEntityType = *doc.RelatedEntityType
	}
	if doc.RelatedEntityID != nil {
		proof.RelatedEntityID = doc.RelatedEntityID.String()
	}
	if proof.RelatedEntityType == domain.RelatedEntityTypeShipment && proof.RelatedEntityID != "" {
		proof.ShipmentID = proof.RelatedEntityID
	}
	if req.ShipmentID != nil && (proof.ShipmentID == "" || req.ShipmentID.String() != proof.ShipmentID) {
		return OwnershipProof{}, ErrOwnershipDenied
	}

	if finalize {
		item, err := s.attachments.Get(ctx, req.TenantID, req.DocumentID, *req.AttachmentID)
		if err != nil {
			if isOwnershipNotFound(err) {
				return OwnershipProof{}, ErrOwnershipDenied
			}
			return OwnershipProof{}, ErrOwnershipUnavailable
		}
		if item == nil || item.ID != *req.AttachmentID || item.DocumentID != req.DocumentID || item.TenantID != req.TenantID || item.Status != domain.AttachmentStatusDraft {
			return OwnershipProof{}, ErrOwnershipDenied
		}
		proof.AttachmentID = item.ID.String()
		proof.AttachmentStatus = item.Status
	}
	return proof, nil
}

func ownershipOperation(operation string) bool {
	switch writeauthority.Operation(operation) {
	case writeauthority.OpDocumentFileUpload,
		writeauthority.OpDocumentAttachmentCreate,
		writeauthority.OpDocumentAttachmentFinalize,
		writeauthority.OpDocumentReadyForSigning,
		writeauthority.OpDocumentCancel,
		writeauthority.OpDocumentArchive:
		return true
	default:
		return false
	}
}

func isOwnershipNotFound(err error) bool {
	var app *apperrors.AppError
	return errors.As(err, &app) && app.Code == apperrors.CodeNotFound
}
