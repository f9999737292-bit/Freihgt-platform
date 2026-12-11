package http

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/document-service/internal/service"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestISS343_017_WrongIssuerDenied(t *testing.T) {
	pub, priv, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	const kid = "iss343-017"
	verifyReg := writeauthority.NewKeyRegistry()
	if err := verifyReg.Register(writeauthority.KeyMaterial{
		KID: kid, Issuer: writeauthority.IssuerGateway, Public: pub,
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	verifier, err := writeauthority.NewVerifier(verifyReg, writeauthority.FixedClock(now))
	if err != nil {
		t.Fatal(err)
	}

	subject := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	body := `{"tenant_id":"` + tenantID + `","owner_company_id":"` + companyID + `"}`
	hash := mustHash(t, http.MethodPost, "/v1/documents", "idem-017", []byte(body), "", nil, "", "")
	binding := map[string]any{
		writeauthority.PinRelatedEntityType: "SHIPMENT",
		writeauthority.PinRelatedEntityID:   shipmentID,
		writeauthority.PinOwnerCompanyID:    companyID,
	}

	accepted := signISS343Grant(t, priv, kid, writeauthority.IssuerGateway, subject, tenantID, companyID, writeauthority.OpDocumentCreate, writeauthority.ResourceParentResource, nil, binding, hash, now)
	if _, err := verifier.Verify(accepted); err != nil {
		t.Fatalf("matching issuer signature must verify: %v", err)
	}

	rejected := signISS343Grant(t, priv, kid, writeauthority.IssuerShipment, subject, tenantID, companyID, writeauthority.OpDocumentCreate, writeauthority.ResourceParentResource, nil, binding, hash, now)
	_, err = verifier.Verify(rejected)
	if err == nil || !issuerBoundaryRejected(err) {
		t.Fatalf("ISS343-017 issuer boundary err=%v", err)
	}

	effects := &boundaryEffects{}
	router := boundaryRouter(t, verifier, effects)
	rec := serveWrite(router, http.MethodPost, "/v1/documents", map[string]string{
		writeauthority.HeaderWriteGrant: rejected,
		"Idempotency-Key":                "idem-017",
	}, body)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "document write grant is not accepted") {
		t.Fatalf("ISS343-017 status=%d body=%s", rec.Code, rec.Body.String())
	}
	if effects.mutations != 0 {
		t.Fatalf("ISS343-017 mutations=%d", effects.mutations)
	}
}

func TestISS343_019_WrongOperationDenied(t *testing.T) {
	issuer, verifier := testGateway(t)
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	subjectID := uuid.NewString()
	documentID := uuid.NewString()
	body := `{"tenant_id":"` + tenantID + `","owner_company_id":"` + companyID + `"}`
	hash := mustHash(t, http.MethodPost, "/v1/documents", "idem-019", []byte(body), "", nil, "", "")
	token := mustIssue(t, issuer, writeauthority.IssueInput{
		Subject: subjectID, ActKind: writeauthority.ActKindUser,
		TenantID: tenantID, CompanyID: companyID,
		Operation:    writeauthority.OpDocumentCancel,
		ResourceType: writeauthority.ResourceDocument,
		ResourceID:   &documentID,
		ResourceBinding: map[string]any{
			writeauthority.PinDocumentID: documentID,
		},
		RequestBindingHash: hash,
	})

	effects := &boundaryEffects{}
	router := boundaryRouter(t, verifier, effects)
	rec := serveWrite(router, http.MethodPost, "/v1/documents", map[string]string{
		writeauthority.HeaderWriteGrant: token,
		"Idempotency-Key":                "idem-019",
		"X-Tenant-ID":                    tenantID,
		"X-Company-ID":                   companyID,
		"X-User-ID":                      subjectID,
	}, body)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "document write operation is not authorized") {
		t.Fatalf("ISS343-019 status=%d body=%s", rec.Code, rec.Body.String())
	}
	if effects.mutations != 0 {
		t.Fatalf("ISS343-019 mutations=%d", effects.mutations)
	}
}

func TestISS343_020_WrongResourceDenied(t *testing.T) {
	issuer, verifier := testGateway(t)
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	subjectID := uuid.NewString()
	grantedDocumentID := uuid.NewString()
	requestedDocumentID := uuid.NewString()
	if grantedDocumentID == requestedDocumentID {
		t.Fatal("resource ids must differ")
	}
	path := "/v1/documents/" + requestedDocumentID + "/cancel"
	body := `{}`
	hash := mustHash(t, http.MethodPost, path, "idem-020", []byte(body), "", nil, "", "")
	token := mustIssue(t, issuer, writeauthority.IssueInput{
		Subject: subjectID, ActKind: writeauthority.ActKindUser,
		TenantID: tenantID, CompanyID: companyID,
		Operation:    writeauthority.OpDocumentCancel,
		ResourceType: writeauthority.ResourceDocument,
		ResourceID:   &grantedDocumentID,
		ResourceBinding: map[string]any{
			writeauthority.PinDocumentID: grantedDocumentID,
		},
		RequestBindingHash: hash,
	})

	effects := &boundaryEffects{}
	router := boundaryRouter(t, verifier, effects)
	rec := serveWrite(router, http.MethodPost, path, map[string]string{
		writeauthority.HeaderWriteGrant: token,
		"Idempotency-Key":                "idem-020",
		"X-Tenant-ID":                    tenantID,
		"X-Company-ID":                   companyID,
		"X-User-ID":                      subjectID,
	}, body)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "document write resource is not authorized") {
		t.Fatalf("ISS343-020 status=%d body=%s", rec.Code, rec.Body.String())
	}
	if effects.mutations != 0 {
		t.Fatalf("ISS343-020 mutations=%d", effects.mutations)
	}
}

func issuerBoundaryRejected(err error) bool {
	return errors.Is(err, writeauthority.ErrKeyIssuerMismatch) ||
		(err != nil && strings.Contains(err.Error(), writeauthority.ErrKeyIssuerMismatch.Error()))
}

func boundaryRouter(t *testing.T, verifier *writeauthority.Verifier, effects *boundaryEffects) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(
		log, nil,
		service.NewDocumentService(&boundaryStore{effects: effects}),
		nil, nil, nil,
		service.NewShipperDocumentService(nil, nil),
		service.NewCarrierDocumentService(nil, nil),
		nil,
		internalauth.Config{Token: writeToken, Environment: "test"},
		writegrant.NewForTest(verifier, nil),
	)
}

func signISS343Grant(t *testing.T, priv ed25519.PrivateKey, kid, issuer, subject, tenantID, companyID string, op writeauthority.Operation, resourceType writeauthority.ResourceType, resourceID *string, binding map[string]any, hash string, now time.Time) string {
	t.Helper()
	claims := jwt.MapClaims{
		"iss": issuer, "aud": writeauthority.Audience, "kid": kid, "sub": subject,
		"act_kind": writeauthority.ActKindUser, "act_service": writeauthority.ActServiceGateway,
		"tenant_id": tenantID, "company_id": companyID,
		"operation": string(op), "resource_type": string(resourceType),
		"resource_binding":     binding,
		"iat":                  now.Unix(),
		"exp":                  now.Add(time.Minute).Unix(),
		"jti":                  uuid.NewString(),
		"request_binding_hash": hash,
	}
	if resourceID != nil {
		claims["resource_id"] = *resourceID
	} else {
		claims["resource_id"] = nil
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	tok.Header["kid"] = kid
	tok.Header["typ"] = writeauthority.TokenType
	signed, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

type boundaryEffects struct {
	mutations int
}

type boundaryStore struct {
	effects *boundaryEffects
}

func (s *boundaryStore) touch() {
	if s != nil && s.effects != nil {
		s.effects.mutations++
	}
}

func (s *boundaryStore) CompanyExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *boundaryStore) ShipmentExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *boundaryStore) CreateDocument(context.Context, domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
	s.touch()
	return nil, nil, nil
}
func (s *boundaryStore) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.DocumentDetail, error) {
	s.touch()
	return nil, nil
}
func (s *boundaryStore) List(context.Context, domain.ListDocumentsFilter) ([]domain.Document, int, error) {
	s.touch()
	return nil, 0, nil
}
func (s *boundaryStore) GetByIDAndTenant(context.Context, uuid.UUID, uuid.UUID) (*domain.Document, error) {
	s.touch()
	return nil, nil
}
func (s *boundaryStore) HasVersions(context.Context, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *boundaryStore) CreateVersion(context.Context, uuid.UUID, domain.CreateDocumentVersionInput) (*domain.DocumentVersion, error) {
	s.touch()
	return nil, nil
}
func (s *boundaryStore) VersionBelongsToDocument(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	s.touch()
	return false, nil
}
func (s *boundaryStore) AddFile(context.Context, uuid.UUID, domain.CreateDocumentFileInput) (*domain.DocumentFile, error) {
	s.touch()
	return nil, nil
}
func (s *boundaryStore) UpdateDocumentStatus(context.Context, uuid.UUID, uuid.UUID, string, int) (*domain.Document, error) {
	s.touch()
	return nil, nil
}
