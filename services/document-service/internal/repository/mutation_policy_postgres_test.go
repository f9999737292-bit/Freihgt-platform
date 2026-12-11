//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/document-service/internal/domain"
	"github.com/freight-platform/document-service/internal/platform/database"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/securityacceptance"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestMutationPolicyPostgresR1(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	adminURL := startPolicyPostgres(t, ctx)
	if err := applyPolicyMigrations(ctx, adminURL); err != nil {
		t.Fatal(err)
	}
	if err := createPolicyAppRole(ctx, adminURL); err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	cfg, err := pgxpool.ParseConfig(policyAppURL(adminURL))
	if err != nil {
		t.Fatal(err)
	}
	database.ConfigurePool(cfg)
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	repo := NewDocumentRepository(app)
	attachments := NewAttachmentRepository(app)

	t.Run("R1-006", func(t *testing.T) {
		doc, version, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		hold, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer hold.Rollback(ctx)
		var locked uuid.UUID
		if err := hold.QueryRow(ctx, `SELECT id FROM documents.documents WHERE id = $1 FOR UPDATE`, doc).Scan(&locked); err != nil {
			t.Fatal(err)
		}
		grantCtx := policyGrantContext(ctx, tenant, company, doc, writeauthority.OpDocumentFileUpload, nil)
		done := make(chan error, 1)
		go func() {
			_, err := repo.addFileWithGrant(grantCtx, doc, policyFile(version))
			done <- err
		}()
		time.Sleep(200 * time.Millisecond)
		if _, err := hold.Exec(ctx, `UPDATE documents.documents SET document_status = 'CANCELLED' WHERE id = $1`, doc); err != nil {
			t.Fatal(err)
		}
		if err := hold.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		err = <-done
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeConflict {
			t.Fatalf("concurrent upload err=%v", err)
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
	})

	t.Run("R1-007", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		attachment := insertPolicyAttachment(t, ctx, admin, doc, tenant)
		hold, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer hold.Rollback(ctx)
		var locked uuid.UUID
		if err := hold.QueryRow(ctx, `SELECT id FROM documents.documents WHERE id = $1 FOR UPDATE`, doc).Scan(&locked); err != nil {
			t.Fatal(err)
		}
		grantCtx := policyGrantContext(ctx, tenant, company, doc, writeauthority.OpDocumentAttachmentFinalize, map[string]any{
			writeauthority.PinDocumentID:   doc.String(),
			writeauthority.PinAttachmentID: attachment.String(),
		})
		done := make(chan error, 1)
		go func() {
			_, err := attachments.finalizeWithGrant(grantCtx, tenant, doc, attachment, time.Now().UTC())
			done <- err
		}()
		time.Sleep(200 * time.Millisecond)
		if _, err := hold.Exec(ctx, `UPDATE documents.documents SET document_status = 'CANCELLED' WHERE id = $1`, doc); err != nil {
			t.Fatal(err)
		}
		if err := hold.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		err = <-done
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeConflict {
			t.Fatalf("concurrent finalize err=%v", err)
		}
		var status string
		if err := admin.QueryRow(ctx, `SELECT status FROM documents.document_attachments WHERE id = $1`, attachment).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != domain.AttachmentStatusDraft {
			t.Fatalf("attachment status=%s", status)
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
	})

	t.Run("R1-008-014", func(t *testing.T) {
		doc, version, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		ctx = policyGrantContext(ctx, tenant, company, doc, writeauthority.OpDocumentFileUpload, nil)
		if _, err := repo.addFileWithGrant(ctx, doc, policyFile(version)); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, `UPDATE documents.documents SET document_status = 'CANCELLED' WHERE id = $1`, doc); err != nil {
			t.Fatal(err)
		}
		replay, err := repo.addFileWithGrant(ctx, doc, policyFile(version))
		if err != nil || replay == nil {
			t.Fatalf("replay err=%v", err)
		}
		fresh := policyGrantContext(context.Background(), tenant, company, doc, writeauthority.OpDocumentFileUpload, nil)
		if _, err := repo.addFileWithGrant(fresh, doc, policyFile(version)); err == nil {
			t.Fatal("new grant wrote a cancelled document")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 1, 1)
		var events int
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.attachment_audit_events WHERE document_id = $1`, doc).Scan(&events); err != nil {
			t.Fatal(err)
		}
		if events != 0 {
			t.Fatalf("audit events=%d", events)
		}
	})

	t.Run("R1-015", func(t *testing.T) {
		doc, version, _, _ := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusCancelled)
		if _, err := repo.AddFile(context.Background(), doc, policyFile(version)); err != nil {
			t.Fatal(err)
		}
		var files int
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.document_files WHERE document_id = $1`, doc).Scan(&files); err != nil {
			t.Fatal(err)
		}
		if files != 1 {
			t.Fatalf("legacy files=%d", files)
		}
	})

	t.Run("R2-cancel-concurrent", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		holdStatusMutation(t, ctx, admin, repo, doc, tenant, company, writeauthority.OpDocumentCancel, domain.DocumentStatusCancelled, domain.DocumentStatusSigned)
	})
	t.Run("R2-archive-concurrent", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusSigned)
		holdStatusMutation(t, ctx, admin, repo, doc, tenant, company, writeauthority.OpDocumentArchive, domain.DocumentStatusArchived, domain.DocumentStatusDraft)
	})
	t.Run("R2-ready-concurrent", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		holdStatusMutation(t, ctx, admin, repo, doc, tenant, company, writeauthority.OpDocumentReadyForSigning, domain.DocumentStatusReadyForSigning, domain.DocumentStatusCancelled)
	})
	t.Run("R2-cancel-invalid", func(t *testing.T) {
		assertStatusDenied(t, ctx, admin, repo, domain.DocumentStatusSigned, writeauthority.OpDocumentCancel, domain.DocumentStatusCancelled, domain.DocumentStatusSigned)
	})
	t.Run("R2-archive-invalid", func(t *testing.T) {
		assertStatusDenied(t, ctx, admin, repo, domain.DocumentStatusDraft, writeauthority.OpDocumentArchive, domain.DocumentStatusArchived, domain.DocumentStatusDraft)
	})
	t.Run("R2-ready-invalid", func(t *testing.T) {
		assertStatusDenied(t, ctx, admin, repo, domain.DocumentStatusRejected, writeauthority.OpDocumentReadyForSigning, domain.DocumentStatusReadyForSigning, domain.DocumentStatusRejected)
	})
	t.Run("R2-ready-without-version", func(t *testing.T) {
		doc, versionID, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		if _, err := admin.Exec(ctx, `DELETE FROM documents.document_versions WHERE id = $1`, versionID); err != nil {
			t.Fatal(err)
		}
		err := statusGrant(t, ctx, admin, repo, doc, tenant, company, writeauthority.OpDocumentReadyForSigning, domain.DocumentStatusReadyForSigning)
		expectPolicyCode(t, err, apperrors.CodeConflict)
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusDraft {
			t.Fatal("ready without a version changed the document")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
	})
	t.Run("R2-cancel-rollback", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusSigned)
		before := policyDocumentVersion(t, ctx, admin, doc)
		err := statusGrant(t, ctx, admin, repo, doc, tenant, company, writeauthority.OpDocumentCancel, domain.DocumentStatusCancelled)
		expectPolicyCode(t, err, apperrors.CodeConflict)
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusSigned || policyDocumentVersion(t, ctx, admin, doc) != before {
			t.Fatal("rejected cancel was not rolled back")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
	})
	t.Run("R2-cross-tenant", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		foreign := uuid.New()
		grantCtx := policyGrantContext(ctx, foreign, company, doc, writeauthority.OpDocumentCancel, nil)
		_, err := repo.updateStatusWithGrant(grantCtx, doc, foreign, domain.DocumentStatusCancelled, policyDocumentVersion(t, ctx, admin, doc))
		expectPolicyCode(t, err, apperrors.CodeNotFound)
		spoof := policyGrantContext(ctx, tenant, company, doc, writeauthority.OpDocumentCancel, nil)
		_, err = repo.updateStatusWithGrant(spoof, doc, uuid.New(), domain.DocumentStatusCancelled, policyDocumentVersion(t, ctx, admin, doc))
		expectPolicyCode(t, err, apperrors.CodeForbidden)
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusDraft {
			t.Fatal("cross-tenant cancel changed the document")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
	})
	t.Run("R2-cross-company", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		grantCtx := policyGrantContext(ctx, tenant, uuid.New(), doc, writeauthority.OpDocumentCancel, nil)
		_, err := repo.updateStatusWithGrant(grantCtx, doc, tenant, domain.DocumentStatusCancelled, policyDocumentVersion(t, ctx, admin, doc))
		expectPolicyCode(t, err, apperrors.CodeForbidden)
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusDraft {
			t.Fatal("cross-company cancel changed the document")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
	})
	t.Run("R2-cancel-replay", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		grantCtx := policyGrantContext(ctx, tenant, company, doc, writeauthority.OpDocumentCancel, nil)
		version := policyDocumentVersion(t, ctx, admin, doc)
		if _, err := repo.updateStatusWithGrant(grantCtx, doc, tenant, domain.DocumentStatusCancelled, version); err != nil {
			t.Fatal(err)
		}
		if _, err := admin.Exec(ctx, `UPDATE documents.documents SET document_status = 'ARCHIVED' WHERE id = $1`, doc); err != nil {
			t.Fatal(err)
		}
		replayed, err := repo.updateStatusWithGrant(grantCtx, doc, tenant, domain.DocumentStatusCancelled, version)
		if err != nil || replayed == nil || replayed.DocumentStatus != domain.DocumentStatusArchived {
			t.Fatalf("replay status=%v err=%v", replayed, err)
		}
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusArchived {
			t.Fatal("replay reapplied cancel")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 1)
	})
	t.Run("R2-ready-and-archive", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		if err := statusGrant(t, ctx, admin, repo, doc, tenant, company, writeauthority.OpDocumentReadyForSigning, domain.DocumentStatusReadyForSigning); err != nil {
			t.Fatal(err)
		}
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusReadyForSigning {
			t.Fatal("ready-for-signing did not commit")
		}
		signed, _, signedTenant, signedCompany := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusSigned)
		if err := statusGrant(t, ctx, admin, repo, signed, signedTenant, signedCompany, writeauthority.OpDocumentArchive, domain.DocumentStatusArchived); err != nil {
			t.Fatal(err)
		}
		if policyStatus(t, ctx, admin, signed) != domain.DocumentStatusArchived {
			t.Fatal("archive did not commit")
		}
		assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 1)
		assertPolicyQuiet(t, ctx, admin, signed, signedTenant, signedCompany, 0, 1)
	})
	t.Run("R2-legacy-cancel", func(t *testing.T) {
		doc, _, tenant, _ := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		if _, err := repo.UpdateDocumentStatus(context.Background(), doc, tenant, domain.DocumentStatusCancelled, policyDocumentVersion(t, ctx, admin, doc)); err != nil {
			t.Fatal(err)
		}
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusCancelled {
			t.Fatal("legacy cancel was blocked")
		}
	})

	t.Run("R3-001", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		claims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		grantCtx := policyContext(ctx, claims)
		type spendResult struct {
			replay bool
			err    error
		}
		out := make(chan spendResult, 2)
		waiting := withSpentTableOverlap(t, ctx, admin, func() {
			for i := 0; i < 2; i++ {
				go func() {
					tx, err := repo.pool.Begin(ctx)
					if err != nil {
						out <- spendResult{err: err}
						return
					}
					replay, err := writegrant.Spend(grantCtx, tx)
					if err != nil {
						_ = tx.Rollback(ctx)
						out <- spendResult{err: err}
						return
					}
					out <- spendResult{replay: replay, err: tx.Commit(ctx)}
				}()
			}
		})
		if waiting < 2 {
			t.Fatalf("R3-001 overlap not proven, waiting=%d", waiting)
		}
		first, second := <-out, <-out
		if first.err != nil || second.err != nil || first.replay == second.replay {
			t.Fatalf("R3-001 first replay=%t err=%v second replay=%t err=%v", first.replay, first.err, second.replay, second.err)
		}
		if policyGrantCount(t, ctx, admin, claims.JWTID) != 1 {
			t.Fatal("R3-001 persisted more than one grant row")
		}
	})
	t.Run("R3-002", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		claims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		before := policyDocumentVersion(t, ctx, admin, doc)
		errs := overlapStatusGrants(t, ctx, admin, repo, doc, tenant, claims, domain.DocumentStatusCancelled, before, claims, domain.DocumentStatusCancelled, before)
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("R3-002 errs=%v %v", errs[0], errs[1])
		}
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusCancelled || policyDocumentVersion(t, ctx, admin, doc) != before+1 {
			t.Fatal("R3-002 applied cancel more than once")
		}
		if policyGrantCount(t, ctx, admin, claims.JWTID) != 1 {
			t.Fatal("R3-002 persisted more than one grant row")
		}
	})
	t.Run("R3-003", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		cancelClaims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		archiveClaims := cancelClaims
		archiveClaims.Operation = writeauthority.OpDocumentArchive
		before := policyDocumentVersion(t, ctx, admin, doc)
		errs := overlapStatusGrants(t, ctx, admin, repo, doc, tenant, cancelClaims, domain.DocumentStatusCancelled, before, archiveClaims, domain.DocumentStatusArchived, before)
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("R3-003 errs=%v %v", errs[0], errs[1])
		}
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusCancelled || policyDocumentVersion(t, ctx, admin, doc) != before+1 {
			t.Fatal("R3-003 changed the document more than once")
		}
		if policyGrantCount(t, ctx, admin, cancelClaims.JWTID) != 1 || policyGrantOperation(t, ctx, admin, cancelClaims.JWTID) != string(writeauthority.OpDocumentCancel) {
			t.Fatal("R3-003 grant tuple was not the committed cancel")
		}
	})
	t.Run("R3-004", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		claims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		before := policyDocumentVersion(t, ctx, admin, doc)
		_ = overlapStatusGrants(t, ctx, admin, repo, doc, tenant, claims, domain.DocumentStatusCancelled, before, claims, domain.DocumentStatusCancelled, before)
		if policyGrantCount(t, ctx, admin, claims.JWTID) != 1 {
			t.Fatal("R3-004 grant was spent twice")
		}
	})
	t.Run("R3-005", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		claims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		before := policyDocumentVersion(t, ctx, admin, doc)
		_ = overlapStatusGrants(t, ctx, admin, repo, doc, tenant, claims, domain.DocumentStatusCancelled, before, claims, domain.DocumentStatusCancelled, before)
		if policyDocumentVersion(t, ctx, admin, doc) != before+1 || policyStatus(t, ctx, admin, doc) != domain.DocumentStatusCancelled {
			t.Fatal("R3-005 document was mutated twice")
		}
	})
	t.Run("R3-006", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		cancelClaims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		archiveClaims := cancelClaims
		archiveClaims.Operation = writeauthority.OpDocumentArchive
		before := policyDocumentVersion(t, ctx, admin, doc)
		errs := overlapStatusGrants(t, ctx, admin, repo, doc, tenant, cancelClaims, domain.DocumentStatusCancelled, before, archiveClaims, domain.DocumentStatusArchived, before)
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("R3-006 errs=%v %v", errs[0], errs[1])
		}
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusCancelled || policyDocumentVersion(t, ctx, admin, doc) != before+1 || policyGrantCount(t, ctx, admin, cancelClaims.JWTID) != 1 {
			t.Fatalf("R3-006 status=%s version=%d spent=%d before=%d", policyStatus(t, ctx, admin, doc), policyDocumentVersion(t, ctx, admin, doc), policyGrantCount(t, ctx, admin, cancelClaims.JWTID), before)
		}
	})
	t.Run("R3-007", func(t *testing.T) {
		doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		claims := policyClaims(tenant, company, doc, writeauthority.OpDocumentCancel, "")
		before := policyDocumentVersion(t, ctx, admin, doc)
		_ = overlapStatusGrants(t, ctx, admin, repo, doc, tenant, claims, domain.DocumentStatusCancelled, before, claims, domain.DocumentStatusCancelled, before)
		var operation, tenantID, companyID string
		if err := admin.QueryRow(ctx, `
			SELECT operation, tenant_id::text, company_id::text
			FROM documents.write_grant_spent WHERE jti = $1::uuid`, claims.JWTID).Scan(&operation, &tenantID, &companyID); err != nil {
			t.Fatal(err)
		}
		if operation != string(claims.Operation) || tenantID != claims.TenantID || companyID != claims.CompanyID || policyGrantCount(t, ctx, admin, claims.JWTID) != 1 {
			t.Fatal("R3-007 stored grant tuple does not match the committed claims")
		}
	})
	t.Run("R3-008", func(t *testing.T) {
		doc, _, _, company := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		foreign := uuid.New()
		claims := policyClaims(foreign, company, doc, writeauthority.OpDocumentCancel, "")
		_, err := repo.updateStatusWithGrant(policyContext(ctx, claims), doc, foreign, domain.DocumentStatusCancelled, policyDocumentVersion(t, ctx, admin, doc))
		expectPolicyCode(t, err, apperrors.CodeNotFound)
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusDraft || policyGrantCount(t, ctx, admin, claims.JWTID) != 0 {
			t.Fatal("R3-008 cross-tenant cancel changed state")
		}
	})
	t.Run("R3-009", func(t *testing.T) {
		doc, _, tenant, _ := insertPolicyDocument(t, ctx, admin, domain.DocumentStatusDraft)
		claims := policyClaims(tenant, uuid.New(), doc, writeauthority.OpDocumentCancel, "")
		_, err := repo.updateStatusWithGrant(policyContext(ctx, claims), doc, tenant, domain.DocumentStatusCancelled, policyDocumentVersion(t, ctx, admin, doc))
		expectPolicyCode(t, err, apperrors.CodeForbidden)
		if policyStatus(t, ctx, admin, doc) != domain.DocumentStatusDraft || policyGrantCount(t, ctx, admin, claims.JWTID) != 0 {
			t.Fatal("R3-009 cross-company cancel changed state")
		}
	})
}

func insertPolicyDocument(t *testing.T, ctx context.Context, admin *pgxpool.Pool, status string) (uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	doc, version, tenant, company := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx, `
		INSERT INTO documents.documents (
			id, tenant_id, document_number, document_type, document_status, owner_company_id, legal_language
		) VALUES ($1, $2, $3, 'ETRN', $4, $5, 'ru-RU')`, doc, tenant, "R1-"+doc.String()[:8], status, company); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `
		INSERT INTO documents.document_versions (id, document_id, version_number)
		VALUES ($1, $2, 1)`, version, doc); err != nil {
		t.Fatal(err)
	}
	return doc, version, tenant, company
}

func insertPolicyAttachment(t *testing.T, ctx context.Context, admin *pgxpool.Pool, doc, tenant uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := admin.Exec(ctx, `
		INSERT INTO documents.document_attachments (
			id, document_id, tenant_id, file_name, media_type, size_bytes, sha256, storage_key, status
		) VALUES ($1, $2, $3, 'act.pdf', 'application/pdf', 4, $4, $5, 'DRAFT')`,
		id, doc, tenant, strings.Repeat("ab", 32), "objects/"+id.String()); err != nil {
		t.Fatal(err)
	}
	return id
}

func policyFile(version uuid.UUID) domain.CreateDocumentFileInput {
	sum := strings.Repeat("cd", 32)
	return domain.CreateDocumentFileInput{
		DocumentVersionID: version, FileType: domain.FileTypePDF, StorageProvider: "S3",
		ObjectKey: "objects/" + version.String(), ChecksumSHA256: &sum,
	}
}

func policyClaims(tenant, company, document uuid.UUID, operation writeauthority.Operation, jti string) writeauthority.GrantClaims {
	if jti == "" {
		jti = uuid.NewString()
	}
	resource := document.String()
	return writeauthority.GrantClaims{
		Issuer: writeauthority.IssuerGateway, Audience: writeauthority.Audience, KeyID: "gw-test",
		Subject: uuid.NewString(), ActKind: writeauthority.ActKindUser, ActService: writeauthority.ActServiceGateway,
		TenantID: tenant.String(), CompanyID: company.String(), Operation: operation,
		ResourceType: writeauthority.ResourceDocument, ResourceID: &resource,
		JWTID: jti, RequestBindingHash: strings.Repeat("ab", 32),
		IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}
}

func policyContext(ctx context.Context, claims writeauthority.GrantClaims) context.Context {
	return writegrant.WithVerified(ctx, writegrant.Verified{Claims: claims})
}

func withSpentTableOverlap(t *testing.T, ctx context.Context, admin *pgxpool.Pool, start func()) int {
	t.Helper()
	hold, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback(ctx)
	if _, err := hold.Exec(ctx, `LOCK TABLE documents.write_grant_spent IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	start()
	deadline := time.Now().Add(20 * time.Second)
	waiting := 0
	for time.Now().Before(deadline) {
		if err := admin.QueryRow(ctx, `
			SELECT count(*) FROM pg_locks
			WHERE relation = 'documents.write_grant_spent'::regclass AND NOT granted`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return waiting
}

func overlapStatusGrants(t *testing.T, ctx context.Context, admin *pgxpool.Pool, repo *DocumentRepository, doc, tenant uuid.UUID, left writeauthority.GrantClaims, leftStatus string, leftVersion int, right writeauthority.GrantClaims, rightStatus string, rightVersion int) [2]error {
	t.Helper()
	out := make(chan error, 2)
	waiting := withSpentTableOverlap(t, ctx, admin, func() {
		go func() {
			_, err := repo.updateStatusWithGrant(policyContext(ctx, left), doc, tenant, leftStatus, leftVersion)
			out <- err
		}()
		go func() {
			_, err := repo.updateStatusWithGrant(policyContext(ctx, right), doc, tenant, rightStatus, rightVersion)
			out <- err
		}()
	})
	if waiting < 2 {
		t.Fatalf("overlap not proven, waiting=%d", waiting)
	}
	return [2]error{<-out, <-out}
}

func policyGrantCount(t *testing.T, ctx context.Context, admin *pgxpool.Pool, jti string) int {
	t.Helper()
	var count int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.write_grant_spent WHERE jti = $1::uuid`, jti).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func policyGrantOperation(t *testing.T, ctx context.Context, admin *pgxpool.Pool, jti string) string {
	t.Helper()
	var operation string
	if err := admin.QueryRow(ctx, `SELECT operation FROM documents.write_grant_spent WHERE jti = $1::uuid`, jti).Scan(&operation); err != nil {
		t.Fatal(err)
	}
	return operation
}

func policyGrantContext(ctx context.Context, tenant, company, document uuid.UUID, operation writeauthority.Operation, binding map[string]any) context.Context {
	resource := document.String()
	if binding == nil && operation == writeauthority.OpDocumentAttachmentFinalize {
		binding = map[string]any{}
	}
	return writegrant.WithVerified(ctx, writegrant.Verified{Claims: writeauthority.GrantClaims{
		Issuer: writeauthority.IssuerGateway, Audience: writeauthority.Audience, KeyID: "gw-test",
		Subject: uuid.NewString(), ActKind: writeauthority.ActKindUser, ActService: writeauthority.ActServiceGateway,
		TenantID: tenant.String(), CompanyID: company.String(), Operation: operation,
		ResourceType: writeauthority.ResourceDocument, ResourceID: &resource, ResourceBinding: binding,
		JWTID: uuid.NewString(), RequestBindingHash: strings.Repeat("ab", 32),
		IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}})
}

func holdStatusMutation(t *testing.T, ctx context.Context, admin *pgxpool.Pool, repo *DocumentRepository, doc, tenant, company uuid.UUID, operation writeauthority.Operation, requested, interim string) {
	t.Helper()
	hold, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback(ctx)
	var locked uuid.UUID
	if err := hold.QueryRow(ctx, `SELECT id FROM documents.documents WHERE id = $1 FOR UPDATE`, doc).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	grantCtx := policyGrantContext(ctx, tenant, company, doc, operation, nil)
	done := make(chan error, 1)
	go func() {
		_, err := repo.updateStatusWithGrant(grantCtx, doc, tenant, requested, policyDocumentVersion(t, ctx, admin, doc))
		done <- err
	}()
	time.Sleep(200 * time.Millisecond)
	if _, err := hold.Exec(ctx, `UPDATE documents.documents SET document_status = $2 WHERE id = $1`, doc, interim); err != nil {
		t.Fatal(err)
	}
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expectPolicyCode(t, <-done, apperrors.CodeConflict)
	if policyStatus(t, ctx, admin, doc) != interim {
		t.Fatalf("stale %s overwrote %s", operation, interim)
	}
	assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
}

func assertStatusDenied(t *testing.T, ctx context.Context, admin *pgxpool.Pool, repo *DocumentRepository, initial string, operation writeauthority.Operation, requested, want string) {
	t.Helper()
	doc, _, tenant, company := insertPolicyDocument(t, ctx, admin, initial)
	err := statusGrant(t, ctx, admin, repo, doc, tenant, company, operation, requested)
	expectPolicyCode(t, err, apperrors.CodeConflict)
	if policyStatus(t, ctx, admin, doc) != want {
		t.Fatalf("status changed from %s", initial)
	}
	assertPolicyQuiet(t, ctx, admin, doc, tenant, company, 0, 0)
}

func statusGrant(t *testing.T, ctx context.Context, admin *pgxpool.Pool, repo *DocumentRepository, doc, tenant, company uuid.UUID, operation writeauthority.Operation, status string) error {
	t.Helper()
	grantCtx := policyGrantContext(ctx, tenant, company, doc, operation, nil)
	_, err := repo.updateStatusWithGrant(grantCtx, doc, tenant, status, policyDocumentVersion(t, ctx, admin, doc))
	return err
}

func policyDocumentVersion(t *testing.T, ctx context.Context, admin *pgxpool.Pool, doc uuid.UUID) int {
	t.Helper()
	var version int
	if err := admin.QueryRow(ctx, `SELECT version FROM documents.documents WHERE id = $1`, doc).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func policyStatus(t *testing.T, ctx context.Context, admin *pgxpool.Pool, doc uuid.UUID) string {
	t.Helper()
	var status string
	if err := admin.QueryRow(ctx, `SELECT document_status FROM documents.documents WHERE id = $1`, doc).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func expectPolicyCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("err=%v want %s", err, code)
	}
}

func assertPolicyQuiet(t *testing.T, ctx context.Context, admin *pgxpool.Pool, doc, tenant, company uuid.UUID, files, spent int) {
	t.Helper()
	var gotFiles, gotSpent, gotEvents int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.document_files WHERE document_id = $1`, doc).Scan(&gotFiles); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, `
		SELECT count(*) FROM documents.write_grant_spent
		WHERE resource_id = $1 AND tenant_id = $2 AND company_id = $3`, doc, tenant, company).Scan(&gotSpent); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM documents.attachment_audit_events WHERE document_id = $1`, doc).Scan(&gotEvents); err != nil {
		t.Fatal(err)
	}
	if gotFiles != files || gotSpent != spent || gotEvents != 0 {
		t.Fatalf("files=%d spent=%d events=%d", gotFiles, gotSpent, gotEvents)
	}
}

func startPolicyPostgres(t *testing.T, ctx context.Context) string {
	t.Helper()
	owned, err := securityacceptance.CreateOwnedDatabase(ctx)
	if err != nil {
		t.Fatalf("external postgres contract: %v", err)
	}
	t.Log("EXTERNAL_POSTGRES_MODE=ENFORCED")
	t.Log("EMBEDDED_POSTGRES_FALLBACK=REJECTED")
	t.Log("ASSIGNED_POSTGRES_CLUSTER=" + owned.Cluster)
	t.Log("ASSIGNED_POSTGRES_ENDPOINT=" + owned.Endpoint)
	t.Cleanup(func() {
		if err := owned.Cleanup(context.Background()); err != nil {
			t.Errorf("owned database cleanup: %v", err)
			return
		}
		t.Log("OWNED_DATABASE_CLEANUP=SUCCESS")
	})
	return owned.URL
}

func applyPolicyMigrations(ctx context.Context, url string) error {
	dir := filepath.Clean(filepath.Join("..", "..", "..", "..", "infrastructure", "migrations"))
	files, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			return err
		}
		results, err := conn.PgConn().Exec(ctx, string(content)).ReadAll()
		_ = conn.Close(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		for _, result := range results {
			if result.Err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(file), result.Err)
			}
		}
	}
	return nil
}

func createPolicyAppRole(ctx context.Context, adminURL string) error {
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	results, err := conn.PgConn().Exec(ctx, `
		CREATE ROLE document_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD 'document_app';
		GRANT document_runtime TO document_app;
		GRANT USAGE ON SCHEMA documents TO document_app;
		GRANT SELECT, INSERT, UPDATE ON
			documents.documents,
			documents.document_versions,
			documents.document_files,
			documents.document_attachments,
			documents.pod_delivery_action_upload_intent,
			documents.pod_delivery_action_evidence
		TO document_app`).ReadAll()
	if err != nil {
		return err
	}
	for _, result := range results {
		if result.Err != nil {
			return result.Err
		}
	}
	return nil
}

func policyAppURL(admin string) string {
	cfg, err := pgx.ParseConfig(admin)
	if err != nil {
		return admin
	}
	host := cfg.Host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("postgres://document_app:document_app@%s:%d/%s?sslmode=disable", host, cfg.Port, cfg.Database)
}
