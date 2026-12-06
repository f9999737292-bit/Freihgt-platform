package service

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestOwnershipPostgresA2B(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool := startOwnershipPostgres(t, ctx)
	if err := pool.QueryRow(ctx, `SELECT 1`).Scan(new(int)); err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE SCHEMA documents`,
		`CREATE TABLE documents.documents (
			id uuid PRIMARY KEY,
			tenant_id uuid NOT NULL,
			document_number text NOT NULL,
			document_type text NOT NULL,
			document_status text NOT NULL,
			owner_company_id uuid NOT NULL,
			related_entity_type text,
			related_entity_id uuid,
			legal_language text NOT NULL,
			created_at timestamptz NOT NULL DEFAULT now(),
			updated_at timestamptz NOT NULL DEFAULT now(),
			version int NOT NULL,
			deleted_at timestamptz
		)`,
		`CREATE TABLE documents.document_versions (
			id uuid PRIMARY KEY,
			document_id uuid NOT NULL
		)`,
		`CREATE TABLE documents.document_attachments (
			id uuid PRIMARY KEY,
			document_id uuid NOT NULL,
			tenant_id uuid NOT NULL,
			document_version_id uuid,
			file_name text NOT NULL,
			media_type text NOT NULL,
			size_bytes bigint NOT NULL,
			sha256 text NOT NULL,
			storage_key text NOT NULL,
			status text NOT NULL,
			idempotency_key text,
			created_at timestamptz NOT NULL DEFAULT now(),
			finalized_at timestamptz
		)`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	otherTenant := uuid.MustParse("88888888-8888-4888-8888-888888888888")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	deletedID := uuid.MustParse("99999999-9999-4999-8999-999999999999")
	attachmentID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	otherAttachment := uuid.MustParse("77777777-7777-4777-8777-777777777777")
	otherDocument := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.documents (
			id, tenant_id, document_number, document_type, document_status, owner_company_id, legal_language, version
		) VALUES ($1,$2,'DOC-1','ETRN','DRAFT',$3,'ru-RU',1)`, documentID, tenant, company); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.documents (
			id, tenant_id, document_number, document_type, document_status, owner_company_id, legal_language, version, deleted_at
		) VALUES ($1,$2,'DOC-2','ETRN','DRAFT',$3,'ru-RU',1,now())`, deletedID, tenant, company); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.documents (
			id, tenant_id, document_number, document_type, document_status, owner_company_id, legal_language, version
		) VALUES ($1,$2,'DOC-3','ETRN','DRAFT',$3,'ru-RU',1)`, otherDocument, tenant, company); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.document_versions (id, document_id) VALUES ($1,$2)`,
		uuid.MustParse("66666666-6666-4666-8666-666666666666"), documentID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.document_attachments (
			id, document_id, tenant_id, file_name, media_type, size_bytes, sha256, storage_key, status
		) VALUES ($1,$2,$3,'a.bin','application/octet-stream',1,'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa','k','DRAFT')`,
		attachmentID, documentID, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO documents.document_attachments (
			id, document_id, tenant_id, file_name, media_type, size_bytes, sha256, storage_key, status
		) VALUES ($1,$2,$3,'b.bin','application/octet-stream',1,'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb','k2','DRAFT')`,
		otherAttachment, otherDocument, tenant); err != nil {
		t.Fatal(err)
	}

	svc := NewDocumentService(repository.NewDocumentRepository(pool))
	svc.UseAttachmentLookup(repository.NewAttachmentRepository(pool))
	before := ownershipCounts(t, ctx, pool)
	proof, err := svc.ProveWriteOwnership(ctx, OwnershipRequest{
		TenantID: tenant, CompanyID: company, DocumentID: documentID,
		Operation: string(writeauthority.OpDocumentAttachmentFinalize), AttachmentID: &attachmentID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if proof.AttachmentID != attachmentID.String() || proof.AttachmentStatus != "DRAFT" {
		t.Fatalf("proof %+v", proof)
	}
	if _, err := svc.ProveWriteOwnership(ctx, OwnershipRequest{
		TenantID: otherTenant, CompanyID: company, DocumentID: documentID,
		Operation: string(writeauthority.OpDocumentFileUpload),
	}); err != ErrOwnershipDenied {
		t.Fatalf("foreign tenant err=%v", err)
	}
	if _, err := svc.ProveWriteOwnership(ctx, OwnershipRequest{
		TenantID: tenant, CompanyID: company, DocumentID: deletedID,
		Operation: string(writeauthority.OpDocumentFileUpload),
	}); err != ErrOwnershipDenied {
		t.Fatalf("deleted err=%v", err)
	}
	if _, err := svc.ProveWriteOwnership(ctx, OwnershipRequest{
		TenantID: tenant, CompanyID: company, DocumentID: documentID,
		Operation: string(writeauthority.OpDocumentAttachmentFinalize), AttachmentID: &otherAttachment,
	}); err != ErrOwnershipDenied {
		t.Fatalf("foreign attachment err=%v", err)
	}
	after := ownershipCounts(t, ctx, pool)
	if before != after {
		t.Fatalf("A2B-012 counts %d -> %d", before, after)
	}
}

func ownershipCounts(t *testing.T, ctx context.Context, pool *pgxpool.Pool) int {
	t.Helper()
	var docs, versions, attachments int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM documents.documents), (SELECT count(*) FROM documents.document_versions), (SELECT count(*) FROM documents.document_attachments)`).Scan(&docs, &versions, &attachments); err != nil {
		t.Fatal(err)
	}
	return docs + versions + attachments
}

func startOwnershipPostgres(t *testing.T, ctx context.Context) *pgxpool.Pool {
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
		Database("freight_a2b").
		Username("freight").
		Password("freight").
		Version(embeddedpostgres.V16))
	if err := pg.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Stop() })
	pool, err := pgxpool.New(ctx, "postgres://freight:freight@127.0.0.1:"+itoaPort(port)+"/freight_a2b?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func itoaPort(port int) string {
	if port == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	for port > 0 {
		i--
		buf[i] = byte('0' + port%10)
		port /= 10
	}
	return string(buf[i:])
}
