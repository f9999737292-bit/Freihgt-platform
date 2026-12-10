package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/writegrant"
)

func TestProtectedRepositoryWriteWithoutGrantDenied(t *testing.T) {
	t.Parallel()
	ctx := writegrant.MarkProtected(context.Background())
	docs := NewDocumentRepository(nil)
	if _, _, err := docs.CreateDocument(ctx, domain.CreateDocumentInput{}); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("create err=%v", err)
	}
	if _, err := docs.AddFile(ctx, uuid.New(), domain.CreateDocumentFileInput{}); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("file err=%v", err)
	}
	if _, err := docs.UpdateDocumentStatus(ctx, uuid.New(), uuid.New(), domain.DocumentStatusCancelled, 1); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("status err=%v", err)
	}
	attachments := NewAttachmentRepository(nil)
	if err := attachments.Insert(ctx, domain.Attachment{}); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("attachment err=%v", err)
	}
	if _, err := attachments.Finalize(ctx, uuid.New(), uuid.New(), uuid.New(), time.Now().UTC()); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("finalize err=%v", err)
	}
	pod := NewPODActionEvidenceRepository(nil)
	if _, err := pod.InsertIntent(ctx, domain.PODActionIntent{}); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("intent err=%v", err)
	}
	if err := pod.MarkIntentUploaded(ctx, uuid.New(), 1); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("upload err=%v", err)
	}
	if _, err := pod.CompleteIntent(ctx, uuid.New(), "abc", "local", nil); codeOf(err) != apperrors.CodeForbidden {
		t.Fatalf("complete err=%v", err)
	}
}

func codeOf(err error) apperrors.Code {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}
