package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestProveWriteOwnershipA2B(t *testing.T) {
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	shipmentID := uuid.MustParse("44444444-4444-4444-8444-444444444444")
	attachmentID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	otherAttachment := uuid.MustParse("77777777-7777-4777-8777-777777777777")
	versionID := uuid.MustParse("66666666-6666-4666-8666-666666666666")
	rel := domain.RelatedEntityTypeShipment

	docs := &ownershipDocs{
		doc: &domain.Document{
			ID: documentID, TenantID: tenant, OwnerCompanyID: company,
			DocumentStatus: domain.DocumentStatusDraft, Version: 4,
			RelatedEntityType: &rel, RelatedEntityID: &shipmentID,
		},
		versions: map[uuid.UUID]bool{versionID: true},
	}
	atts := &ownershipAtts{item: &domain.Attachment{
		ID: attachmentID, DocumentID: documentID, TenantID: tenant, Status: domain.AttachmentStatusDraft,
	}}
	svc := NewDocumentService(docs)
	svc.UseAttachmentLookup(atts)

	t.Run("A2B-001", func(t *testing.T) {
		proof, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentFileUpload), ShipmentID: &shipmentID,
			DocumentVersionID: &versionID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if proof.Authority != "document_owner" || proof.OwnerCompanyID != company.String() || proof.ShipmentID != shipmentID.String() || proof.DocumentVersion != 4 {
			t.Fatalf("proof %+v", proof)
		}
		if proof.DocumentStatus != domain.DocumentStatusDraft || docs.writes != 0 || atts.writes != 0 {
			t.Fatalf("A2B-012 writes docs=%d atts=%d", docs.writes, atts.writes)
		}
	})

	t.Run("A2B-002", func(t *testing.T) {
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: uuid.New(), CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentFileUpload),
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-003", func(t *testing.T) {
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: uuid.New(), DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentCancel),
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-006", func(t *testing.T) {
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentAttachmentFinalize), AttachmentID: &otherAttachment,
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-007", func(t *testing.T) {
		docs.deleted = documentID
		t.Cleanup(func() { docs.deleted = uuid.Nil })
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentArchive),
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-008", func(t *testing.T) {
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentCreate),
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-009", func(t *testing.T) {
		docs.doc.DocumentStatus = domain.DocumentStatusSigned
		t.Cleanup(func() { docs.doc.DocumentStatus = domain.DocumentStatusDraft })
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentReadyForSigning),
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-010", func(t *testing.T) {
		atts.item.Status = domain.AttachmentStatusFinalized
		t.Cleanup(func() { atts.item.Status = domain.AttachmentStatusDraft })
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentAttachmentFinalize), AttachmentID: &attachmentID,
		})
		if !errors.Is(err, ErrOwnershipDenied) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-011", func(t *testing.T) {
		docs.fail = errors.New("db down")
		t.Cleanup(func() { docs.fail = nil })
		_, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentFileUpload),
		})
		if !errors.Is(err, ErrOwnershipUnavailable) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("A2B-012", func(t *testing.T) {
		if _, err := svc.ProveWriteOwnership(context.Background(), OwnershipRequest{
			TenantID: tenant, CompanyID: company, DocumentID: documentID,
			Operation: string(writeauthority.OpDocumentAttachmentCreate),
		}); err != nil {
			t.Fatal(err)
		}
		if docs.writes != 0 || atts.writes != 0 {
			t.Fatalf("writes docs=%d atts=%d", docs.writes, atts.writes)
		}
	})

	t.Run("A2B-013", func(t *testing.T) {
		ops := []string{
			string(writeauthority.OpDocumentFileUpload),
			string(writeauthority.OpDocumentAttachmentCreate),
			string(writeauthority.OpDocumentAttachmentFinalize),
			string(writeauthority.OpDocumentReadyForSigning),
			string(writeauthority.OpDocumentCancel),
			string(writeauthority.OpDocumentArchive),
		}
		docs.doc.DocumentStatus = domain.DocumentStatusDraft
		for _, op := range ops {
			req := OwnershipRequest{TenantID: tenant, CompanyID: company, DocumentID: documentID, Operation: op}
			if op == string(writeauthority.OpDocumentAttachmentFinalize) {
				req.AttachmentID = &attachmentID
			}
			if op == string(writeauthority.OpDocumentArchive) {
				docs.doc.DocumentStatus = domain.DocumentStatusSigned
			}
			if _, err := svc.ProveWriteOwnership(context.Background(), req); err != nil {
				t.Fatalf("%s: %v", op, err)
			}
			docs.doc.DocumentStatus = domain.DocumentStatusDraft
		}
	})
}

type ownershipDocs struct {
	doc      *domain.Document
	deleted  uuid.UUID
	fail     error
	versions map[uuid.UUID]bool
	writes   int
}

func (s *ownershipDocs) CompanyExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.writes++
	return false, nil
}
func (s *ownershipDocs) ShipmentExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.writes++
	return false, nil
}
func (s *ownershipDocs) CreateDocument(context.Context, domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
	s.writes++
	return nil, nil, errors.New("write")
}
func (s *ownershipDocs) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.DocumentDetail, error) {
	s.writes++
	return nil, errors.New("write")
}
func (s *ownershipDocs) List(context.Context, domain.ListDocumentsFilter) ([]domain.Document, int, error) {
	s.writes++
	return nil, 0, errors.New("write")
}
func (s *ownershipDocs) GetByIDAndTenant(_ context.Context, id, tenantID uuid.UUID) (*domain.Document, error) {
	if s.fail != nil {
		return nil, s.fail
	}
	if s.deleted == id || s.doc == nil || s.doc.ID != id || s.doc.TenantID != tenantID {
		return nil, apperrors.NotFound("document not found")
	}
	return s.doc, nil
}
func (s *ownershipDocs) HasVersions(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (s *ownershipDocs) CreateVersion(context.Context, uuid.UUID, domain.CreateDocumentVersionInput) (*domain.DocumentVersion, error) {
	s.writes++
	return nil, errors.New("write")
}
func (s *ownershipDocs) VersionBelongsToDocument(_ context.Context, versionID, _ uuid.UUID) (bool, error) {
	return s.versions[versionID], nil
}
func (s *ownershipDocs) AddFile(context.Context, uuid.UUID, domain.CreateDocumentFileInput) (*domain.DocumentFile, error) {
	s.writes++
	return nil, errors.New("write")
}
func (s *ownershipDocs) UpdateDocumentStatus(context.Context, uuid.UUID, uuid.UUID, string, int) (*domain.Document, error) {
	s.writes++
	return nil, errors.New("write")
}

type ownershipAtts struct {
	item   *domain.Attachment
	writes int
}

func (a *ownershipAtts) Get(_ context.Context, tenantID, documentID, attachmentID uuid.UUID) (*domain.Attachment, error) {
	if a.item == nil || a.item.ID != attachmentID || a.item.DocumentID != documentID || a.item.TenantID != tenantID {
		return nil, apperrors.NotFound("attachment not found")
	}
	return a.item, nil
}
