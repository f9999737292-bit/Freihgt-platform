package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/platform/storage"
	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestMutationPolicyR1(t *testing.T) {
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	versionID := uuid.MustParse("66666666-6666-4666-8666-666666666666")
	attachmentID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	pdf := []byte("%PDF-1.7 mutation-policy")

	docs := &policyDocs{doc: &domain.Document{
		ID: documentID, TenantID: tenant, OwnerCompanyID: company,
		DocumentStatus: domain.DocumentStatusCancelled,
	}}
	files := newDocumentService(docs)
	files.RequireVerifiedWrites()
	store := &policyStore{body: pdf}
	repo := &policyRepo{item: &domain.Attachment{
		ID: attachmentID, DocumentID: documentID, TenantID: tenant,
		FileName: "act.pdf", MediaType: "application/pdf",
		SizeBytes: int64(len(pdf)), SHA256: domain.SHA256Hex(pdf),
		StorageKey: "tenants/t/documents/d/attachments/a", Status: domain.AttachmentStatusDraft,
	}}
	attachments := &AttachmentService{docs: docs, store: store, repo: repo, maxByte: domain.MaxAttachmentBytes}
	attachments.RequireVerifiedWrites()

	uploadCtx := granted(tenant, company, documentID, writeauthority.OpDocumentFileUpload, nil)
	createCtx := granted(tenant, company, documentID, writeauthority.OpDocumentAttachmentCreate, nil)
	finalizeCtx := granted(tenant, company, documentID, writeauthority.OpDocumentAttachmentFinalize, map[string]any{
		writeauthority.PinDocumentID:   documentID.String(),
		writeauthority.PinAttachmentID: attachmentID.String(),
	})

	t.Run("R1-001", func(t *testing.T) {
		_, err := files.AddFile(uploadCtx, documentID, fileInput(tenant, versionID))
		if !statusDenied(err) || docs.files != 0 {
			t.Fatalf("err=%v files=%d", err, docs.files)
		}
	})
	t.Run("R1-002", func(t *testing.T) {
		_, err := attachments.Create(createCtx, documentID, CreateAttachmentInput{
			TenantID: tenant, FileName: "act.pdf", MediaType: "application/pdf", Body: bytes.NewReader(pdf),
		})
		if !statusDenied(err) || store.puts != 0 || repo.inserts != 0 {
			t.Fatalf("err=%v puts=%d inserts=%d", err, store.puts, repo.inserts)
		}
	})
	t.Run("R1-003", func(t *testing.T) {
		_, err := attachments.Finalize(finalizeCtx, tenant, documentID, attachmentID, nil)
		if !statusDenied(err) || repo.finalizes != 0 || repo.audits != 0 || store.gets != 0 {
			t.Fatalf("err=%v finalizes=%d audits=%d gets=%d", err, repo.finalizes, repo.audits, store.gets)
		}
	})
	t.Run("R1-004", func(t *testing.T) {
		before := docs.files
		_, err := files.AddFile(uploadCtx, documentID, fileInput(tenant, versionID))
		if err == nil || docs.files != before {
			t.Fatalf("grant bypassed status err=%v files=%d", err, docs.files)
		}
	})
	t.Run("R1-005", func(t *testing.T) {
		for _, status := range []string{
			domain.DocumentStatusDraft, domain.DocumentStatusRejected, domain.DocumentStatusReadyForSigning,
			domain.DocumentStatusSigningInProgress, domain.DocumentStatusCancelled, domain.DocumentStatusSigned,
			domain.DocumentStatusSentToOperator, domain.DocumentStatusAccepted, domain.DocumentStatusArchived,
		} {
			docs.doc.DocumentStatus = status
			allowed := domain.AllowOwnershipState(string(writeauthority.OpDocumentFileUpload), status, false)
			filesBefore := docs.files
			_, uploadErr := files.AddFile(uploadCtx, documentID, fileInput(tenant, versionID))
			if allowed != (uploadErr == nil && docs.files == filesBefore+1) {
				t.Fatalf("upload status=%s allowed=%t err=%v files=%d", status, allowed, uploadErr, docs.files)
			}
			putsBefore := store.puts
			_, createErr := attachments.Create(createCtx, documentID, CreateAttachmentInput{
				TenantID: tenant, FileName: "act.pdf", MediaType: "application/pdf", Body: bytes.NewReader(pdf),
			})
			created := createErr == nil && store.puts == putsBefore+1
			if allowed != created {
				t.Fatalf("create status=%s allowed=%t err=%v", status, allowed, createErr)
			}
			finalBefore := repo.finalizes
			_, finalErr := attachments.Finalize(finalizeCtx, tenant, documentID, attachmentID, nil)
			finalized := finalErr == nil && repo.finalizes == finalBefore+1
			if allowed != finalized {
				t.Fatalf("finalize status=%s allowed=%t err=%v", status, allowed, finalErr)
			}
		}
	})
	t.Run("R1-009", func(t *testing.T) {
		docs.doc.DocumentStatus = domain.DocumentStatusDraft
		repo.insertErr = errors.New("insert failed")
		puts := store.puts
		deletes := store.deletes
		_, err := attachments.Create(createCtx, documentID, CreateAttachmentInput{
			TenantID: tenant, FileName: "act.pdf", MediaType: "application/pdf", Body: bytes.NewReader(pdf),
		})
		repo.insertErr = nil
		if err == nil || store.puts != puts+1 || store.deletes != deletes+1 {
			t.Fatalf("compensation err=%v puts=%d deletes=%d", err, store.puts, store.deletes)
		}
	})
	t.Run("R1-013", func(t *testing.T) {
		docs.doc.DocumentStatus = domain.DocumentStatusDraft
		if _, err := files.AddFile(uploadCtx, documentID, fileInput(tenant, versionID)); err != nil {
			t.Fatal(err)
		}
		if _, err := attachments.Create(createCtx, documentID, CreateAttachmentInput{
			TenantID: tenant, FileName: "act.pdf", MediaType: "application/pdf", Body: bytes.NewReader(pdf),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := attachments.Finalize(finalizeCtx, tenant, documentID, attachmentID, nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("R1-015", func(t *testing.T) {
		legacyDocs := &policyDocs{doc: &domain.Document{
			ID: documentID, TenantID: tenant, OwnerCompanyID: company, DocumentStatus: domain.DocumentStatusCancelled,
		}}
		legacy := newDocumentService(legacyDocs)
		if _, err := legacy.AddFile(context.Background(), documentID, fileInput(tenant, versionID)); err != nil || legacyDocs.files != 1 {
			t.Fatalf("legacy err=%v files=%d", err, legacyDocs.files)
		}
		legacyAttachments := &AttachmentService{docs: legacyDocs, store: &policyStore{body: pdf}, repo: &policyRepo{item: repo.item}, maxByte: domain.MaxAttachmentBytes}
		if _, err := legacyAttachments.Create(context.Background(), documentID, CreateAttachmentInput{
			TenantID: tenant, FileName: "act.pdf", MediaType: "application/pdf", Body: bytes.NewReader(pdf),
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func newDocumentService(docs *policyDocs) *DocumentService {
	return &DocumentService{documents: docs, objects: byteStore{body: []byte("file-bytes")}}
}

func fileInput(tenant, version uuid.UUID) domain.CreateDocumentFileInput {
	sum := domain.SHA256Hex([]byte("file-bytes"))
	size := int64(len("file-bytes"))
	return domain.CreateDocumentFileInput{
		TenantID: tenant, DocumentVersionID: version, FileType: domain.FileTypePDF,
		StorageProvider: "S3", ObjectKey: "objects/file", ChecksumSHA256: &sum, FileSizeBytes: &size,
	}
}

func granted(tenant, company, documentID uuid.UUID, operation writeauthority.Operation, binding map[string]any) context.Context {
	resource := documentID.String()
	claims := writeauthority.GrantClaims{
		Issuer: writeauthority.IssuerGateway, Audience: writeauthority.Audience, KeyID: "gw-test",
		Subject: uuid.NewString(), ActKind: writeauthority.ActKindUser, ActService: writeauthority.ActServiceGateway,
		TenantID: tenant.String(), CompanyID: company.String(), Operation: operation,
		ResourceType: writeauthority.ResourceDocument, ResourceID: &resource, ResourceBinding: binding,
		JWTID: uuid.NewString(), RequestBindingHash: "abababababababababababababababababababababababababababababababab",
		IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix(),
	}
	if operation == writeauthority.OpDocumentFileUpload {
		claims.ResourceBinding = map[string]any{
			writeauthority.PinContentSHA256: domain.SHA256Hex([]byte("file-bytes")),
			writeauthority.PinByteSize:      "10",
		}
	}
	return writegrant.WithVerified(context.Background(), writegrant.Verified{Claims: claims})
}

func statusDenied(err error) bool {
	var app *apperrors.AppError
	return errors.As(err, &app) && app.Code == apperrors.CodeConflict && app.Details["document_status"] == domain.DocumentStatusCancelled
}

type policyDocs struct {
	doc   *domain.Document
	files int
}

func (s *policyDocs) CompanyExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}
func (s *policyDocs) ShipmentExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}
func (s *policyDocs) CreateDocument(context.Context, domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
	return nil, nil, errors.New("write")
}
func (s *policyDocs) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.DocumentDetail, error) {
	return nil, errors.New("write")
}
func (s *policyDocs) List(context.Context, domain.ListDocumentsFilter) ([]domain.Document, int, error) {
	return nil, 0, errors.New("write")
}
func (s *policyDocs) GetByIDAndTenant(context.Context, uuid.UUID, uuid.UUID) (*domain.Document, error) {
	return s.doc, nil
}
func (s *policyDocs) HasVersions(context.Context, uuid.UUID) (bool, error) { return true, nil }
func (s *policyDocs) CreateVersion(context.Context, uuid.UUID, domain.CreateDocumentVersionInput) (*domain.DocumentVersion, error) {
	return nil, errors.New("write")
}
func (s *policyDocs) VersionBelongsToDocument(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}
func (s *policyDocs) AddFile(context.Context, uuid.UUID, domain.CreateDocumentFileInput) (*domain.DocumentFile, error) {
	s.files++
	return &domain.DocumentFile{}, nil
}
func (s *policyDocs) UpdateDocumentStatus(context.Context, uuid.UUID, uuid.UUID, string, int) (*domain.Document, error) {
	return nil, errors.New("write")
}

type policyStore struct {
	body    []byte
	puts    int
	deletes int
	gets    int
}

func (s *policyStore) Put(context.Context, string, io.Reader, int64) (int64, error) {
	s.puts++
	return int64(len(s.body)), nil
}
func (s *policyStore) Get(context.Context, string) (io.ReadCloser, error) {
	s.gets++
	return io.NopCloser(bytes.NewReader(s.body)), nil
}
func (s *policyStore) Exists(context.Context, string) (bool, error) { return true, nil }
func (s *policyStore) Metadata(context.Context, string) (storage.ObjectMetadata, error) {
	return storage.ObjectMetadata{}, nil
}
func (s *policyStore) Delete(context.Context, string) error {
	s.deletes++
	return nil
}

type byteStore struct{ body []byte }

func (s byteStore) Put(context.Context, string, io.Reader, int64) (int64, error) {
	return int64(len(s.body)), nil
}
func (s byteStore) Get(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.body)), nil
}
func (byteStore) Exists(context.Context, string) (bool, error) { return true, nil }
func (byteStore) Metadata(context.Context, string) (storage.ObjectMetadata, error) {
	return storage.ObjectMetadata{}, nil
}
func (byteStore) Delete(context.Context, string) error { return nil }

type policyRepo struct {
	stubRepo
	item      *domain.Attachment
	inserts   int
	finalizes int
	audits    int
	insertErr error
}

func (r *policyRepo) Insert(_ context.Context, item domain.Attachment) error {
	if r.insertErr != nil {
		return r.insertErr
	}
	r.inserts++
	copied := item
	r.item = &copied
	return nil
}
func (r *policyRepo) Get(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*domain.Attachment, error) {
	return r.item, nil
}
func (r *policyRepo) Finalize(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) (*domain.Attachment, error) {
	r.finalizes++
	item := *r.item
	item.Status = domain.AttachmentStatusFinalized
	return &item, nil
}
func (r *policyRepo) InsertAudit(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID, *uuid.UUID, *uuid.UUID, string, string) error {
	r.audits++
	return nil
}
