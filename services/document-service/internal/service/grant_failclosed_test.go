package service

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/platform/storage"
)

func TestB1R1ProtectedServiceCallWithoutGrantDenied(t *testing.T) {
	t.Parallel()
	created := 0
	svc := NewDocumentService(&mockDocumentStore{
		createFn: func(context.Context, domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
			created++
			return &domain.Document{}, &domain.DocumentVersion{}, nil
		},
	})
	svc.RequireVerifiedWrites()
	_, err := svc.Create(context.Background(), domain.CreateDocumentInput{
		TenantID: uuid.New(), DocumentNumber: "DOC-1", DocumentType: "ETRN",
		OwnerCompanyID: uuid.New(), LegalLanguage: "ru-RU",
	})
	if codeOf(err) != apperrors.CodeForbidden || created != 0 {
		t.Fatalf("B1R1-015 create code=%s writes=%d err=%v", codeOf(err), created, err)
	}

	repo := &stubRepo{}
	attachments := &AttachmentService{repo: repo, maxByte: 1024}
	attachments.RequireVerifiedWrites()
	if _, err := attachments.Create(context.Background(), uuid.New(), CreateAttachmentInput{TenantID: uuid.New()}); codeOf(err) != apperrors.CodeForbidden || repo.inserts != 0 {
		t.Fatalf("B1R1-015 attachment err=%v inserts=%d", err, repo.inserts)
	}
	if _, err := attachments.Finalize(context.Background(), uuid.New(), uuid.New(), uuid.New(), nil); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("B1R1-015 finalize err=%v", err)
	}

	store := newMemActionStore()
	objects := &putProbe{}
	pod := NewPODActionEvidenceService(store, objects, 1024, ActionObjectPlacement{StorageProvider: "local"})
	pod.RequireVerifiedWrites()
	world := newWorld()
	if _, err := pod.CreateUploadIntent(context.Background(), world.input("closed")); codeOf(err) != apperrors.CodeForbidden || store.inserts != 0 {
		t.Fatalf("B1R1-015 pod intent err=%v inserts=%d", err, store.inserts)
	}
	if err := pod.UploadContent(context.Background(), uuid.New(), "token", bytes.NewReader([]byte("jpeg")), domain.SubjectConfirmation{}); codeOf(err) != apperrors.CodeForbidden || objects.puts != 0 {
		t.Fatalf("B1R1-014 content err=%v puts=%d", err, objects.puts)
	}
	if _, err := pod.CompleteUpload(context.Background(), uuid.New(), "abc", domain.SubjectConfirmation{}); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("B1R1-015 complete err=%v", err)
	}
}

type putProbe struct {
	puts int
}

func (p *putProbe) Put(context.Context, string, io.Reader, int64) (int64, error) {
	p.puts++
	return 1, nil
}

func (p *putProbe) Get(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

func (p *putProbe) Exists(context.Context, string) (bool, error) { return false, nil }

func (p *putProbe) Metadata(context.Context, string) (storage.ObjectMetadata, error) {
	return storage.ObjectMetadata{}, nil
}

func (p *putProbe) Delete(context.Context, string) error { return nil }
