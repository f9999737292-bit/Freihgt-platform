package repository

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/document-service/internal/domain"
	"github.com/freight-platform/document-service/internal/platform/database"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestMutationPolicyPostgresR1(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	adminURL := startPolicyPostgres(t)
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

func startPolicyPostgres(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(uint32(port)).
		RuntimePath(filepath.Join(t.TempDir(), "pg-runtime")).
		DataPath(filepath.Join(t.TempDir(), "pg-data")).
		Database("freight_r1").
		Username("freight").
		Password("freight").
		Version(embeddedpostgres.V16))
	if err := pg.Start(); err != nil {
		t.Fatalf("start embedded postgres: %v", err)
	}
	t.Cleanup(func() { _ = pg.Stop() })
	return fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/freight_r1?sslmode=disable", port)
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
	return fmt.Sprintf("postgres://document_app:document_app@%s:%d/%s?sslmode=disable", cfg.Host, cfg.Port, cfg.Database)
}
