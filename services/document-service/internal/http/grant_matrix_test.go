package http

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestGrantMatrix(t *testing.T) {
	issuer, verifier := testGateway(t)
	authority := writegrant.NewForTest(verifier, nil)
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	subjectID := uuid.NewString()
	shipmentID := uuid.NewString()
	body := `{"tenant_id":"` + tenantID + `","owner_company_id":"` + companyID + `","related_entity_type":"SHIPMENT","related_entity_id":"` + shipmentID + `"}`
	path := "/v1/documents"
	hash := mustHash(t, http.MethodPost, path, "idem-1", []byte(body), "", nil, "", "")
	token := mustIssue(t, issuer, writeauthority.IssueInput{
		Subject: subjectID, ActKind: writeauthority.ActKindUser, TenantID: tenantID, CompanyID: companyID,
		Operation: writeauthority.OpDocumentCreate, ResourceType: writeauthority.ResourceParentResource,
		ResourceBinding: map[string]any{
			writeauthority.PinRelatedEntityType: "SHIPMENT",
			writeauthority.PinRelatedEntityID:   shipmentID,
			writeauthority.PinOwnerCompanyID:    companyID,
		},
		RequestBindingHash: hash,
	})

	var calls int
	router := chi.NewRouter()
	router.With(authority.Require(writeauthority.OpDocumentCreate)).Post("/v1/documents", func(w http.ResponseWriter, r *http.Request) {
		calls++
		verified, ok := writegrant.From(r.Context())
		if !ok || verified.Claims.TenantID != tenantID || verified.Claims.CompanyID != companyID {
			t.Errorf("trusted context missing")
		}
		w.WriteHeader(http.StatusCreated)
	})

	do := func(tok string, raw string, header map[string]string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(raw))
		if tok != "" {
			req.Header.Set(writeauthority.HeaderWriteGrant, tok)
		}
		req.Header.Set("Idempotency-Key", "idem-1")
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := do(token, body, nil); code != http.StatusCreated {
		t.Fatalf("GRANT-001 status=%d", code)
	}
	if calls != 1 {
		t.Fatalf("calls=%d", calls)
	}
	if code := do("", body, nil); code != http.StatusUnauthorized {
		t.Fatalf("GRANT-002 status=%d", code)
	}
	if code := do(token+"x", body, nil); code != http.StatusForbidden {
		t.Fatalf("GRANT-003 status=%d", code)
	}
	if code := do(token, body, map[string]string{"X-Tenant-ID": uuid.NewString()}); code != http.StatusForbidden {
		t.Fatalf("GRANT-007 status=%d", code)
	}
	if code := do(token, body, map[string]string{"X-Company-ID": uuid.NewString(), "X-Role": "PLATFORM_ADMIN"}); code != http.StatusForbidden {
		t.Fatalf("GRANT-008 status=%d", code)
	}
	if code := do(token, body, map[string]string{"X-User-ID": uuid.NewString()}); code != http.StatusForbidden {
		t.Fatalf("GRANT-009 status=%d", code)
	}
	if code := do(token, `{"changed":true}`, nil); code != http.StatusForbidden {
		t.Fatalf("modified body status=%d", code)
	}
	if calls != 1 {
		t.Fatalf("unauthorized calls=%d", calls)
	}

	expiredIssuer, expiredVerifier := testGatewayAt(t, time.Now().Add(-2*time.Minute))
	expiredToken := mustIssue(t, expiredIssuer, writeauthority.IssueInput{
		Subject: subjectID, ActKind: writeauthority.ActKindUser, TenantID: tenantID, CompanyID: companyID,
		Operation: writeauthority.OpDocumentCreate, ResourceType: writeauthority.ResourceParentResource,
		ResourceBinding: map[string]any{
			writeauthority.PinRelatedEntityType: "SHIPMENT",
			writeauthority.PinRelatedEntityID:   shipmentID,
			writeauthority.PinOwnerCompanyID:    companyID,
		},
		RequestBindingHash: hash,
	})
	expiredAuthority := writegrant.NewForTest(expiredVerifier, nil)
	expiredRouter := chi.NewRouter()
	expiredRouter.With(expiredAuthority.Require(writeauthority.OpDocumentCreate)).Post("/v1/documents", func(http.ResponseWriter, *http.Request) {
		t.Fatal("expired grant reached the handler")
	})
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(writeauthority.HeaderWriteGrant, expiredToken)
	req.Header.Set("Idempotency-Key", "idem-1")
	rec := httptest.NewRecorder()
	expiredRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("GRANT-004 status=%d", rec.Code)
	}
}

func TestByteGrantRejectsChecksumMismatch(t *testing.T) {
	issuer, verifier := testGateway(t)
	authority := writegrant.NewForTest(verifier, nil)
	body := []byte("file-bytes")
	size := int64(len(body))
	digest := sha256.Sum256(body)
	sum := hex.EncodeToString(digest[:])
	path := "/v1/documents/" + uuid.NewString() + "/attachments"
	hash := mustHash(t, http.MethodPost, path, "", []byte("{}"), sum, &size, "", "application/pdf")
	documentID := strings.TrimPrefix(strings.TrimSuffix(path, "/attachments"), "/v1/documents/")
	token := mustIssue(t, issuer, writeauthority.IssueInput{
		Subject: uuid.NewString(), ActKind: writeauthority.ActKindUser,
		TenantID: uuid.NewString(), CompanyID: uuid.NewString(),
		Operation: writeauthority.OpDocumentAttachmentCreate, ResourceType: writeauthority.ResourceDocument,
		ResourceID: &documentID,
		ResourceBinding: map[string]any{
			writeauthority.PinDocumentID:    documentID,
			writeauthority.PinContentSHA256: strings.Repeat("ab", 32),
			writeauthority.PinByteSize:      "10",
		},
		RequestBindingHash: hash,
	})
	router := chi.NewRouter()
	router.With(authority.Require(writeauthority.OpDocumentAttachmentCreate)).Post("/v1/documents/{id}/attachments", func(http.ResponseWriter, *http.Request) {
		t.Fatal("checksum mismatch reached the handler")
	})
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	req.Header.Set(writeauthority.HeaderWriteGrant, token)
	req.Header.Set("Content-Type", "application/pdf")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusForbidden {
		t.Fatalf("checksum status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLegacyPodAndSigningRecoveryStayClosed(t *testing.T) {
	logRouter := writeRouter(t)
	issuer, _ := testGateway(t)
	documentID := uuid.NewString()
	companyID := uuid.NewString()
	hash := mustHash(t, http.MethodPost, "/internal/v1/pod-uploads", "idem", []byte("{}"), "", nil, "", "")
	token := mustIssue(t, issuer, writeauthority.IssueInput{
		Subject: uuid.NewString(), ActKind: writeauthority.ActKindUser,
		TenantID: uuid.NewString(), CompanyID: companyID,
		Operation: writeauthority.OpDocumentCreate, ResourceType: writeauthority.ResourceParentResource,
		ResourceBinding: map[string]any{
			writeauthority.PinRelatedEntityType: "SHIPMENT",
			writeauthority.PinRelatedEntityID:   uuid.NewString(),
			writeauthority.PinOwnerCompanyID:    companyID,
		},
		RequestBindingHash: hash,
	})
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/pod-uploads", strings.NewReader(`{}`))
	req.Header.Set(writeauthority.HeaderWriteGrant, token)
	req.Header.Set("X-Internal-Service-Token", writeToken)
	rec := httptest.NewRecorder()
	logRouter.ServeHTTP(rec, req)
	if rec.Code < 400 {
		t.Fatalf("legacy pod status=%d", rec.Code)
	}

	recovery := httptest.NewRequest(http.MethodPost, "/v1/documents/"+documentID+"/signing-recovery", strings.NewReader(`{}`))
	recovery.Header.Set(writeauthority.HeaderWriteGrant, token)
	recovery.Header.Set("X-Internal-Service-Token", writeToken)
	recoveryRec := httptest.NewRecorder()
	logRouter.ServeHTTP(recoveryRec, recovery)
	if recoveryRec.Code != http.StatusForbidden {
		t.Fatalf("GRANT-017 status=%d", recoveryRec.Code)
	}
}

func TestPODWriteClosedWithoutVerifier(t *testing.T) {
	router := NewRouter(discardLog(), nil, nil, nil, nil, nil, nil, nil, nil, internalauth.Config{Token: writeToken, Environment: "test"}, nil)
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/pod-action-evidence/upload-intents", strings.NewReader(`{}`))
	req.Header.Set(internalauth.HeaderName, writeToken)
	req.Header.Set("X-Internal-Service-Name", "shipment-service")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unconfigured pod write status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCrossServiceGrantsAreNotPassedHere(t *testing.T) {
	// GRANT-018 needs the A2 HTTP POD flow. GRANT-020 needs a live shipment authority change.
	if false {
		t.Fatal("do not mark GRANT-018 or GRANT-020 as passed from document-service fixtures")
	}
}

func testGateway(t *testing.T) (*writeauthority.Issuer, *writeauthority.Verifier) {
	t.Helper()
	return testGatewayAt(t, time.Now())
}

func testGatewayAt(t *testing.T, issued time.Time) (*writeauthority.Issuer, *writeauthority.Verifier) {
	t.Helper()
	pub, priv, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	signing := writeauthority.NewKeyRegistry()
	if err := signing.Register(writeauthority.KeyMaterial{KID: "gw-test", Issuer: writeauthority.IssuerGateway, Public: pub, Private: priv, SigningKey: true}); err != nil {
		t.Fatal(err)
	}
	issuer, err := writeauthority.NewIssuer(writeauthority.IssuerGateway, signing, writeauthority.FixedClock(issued))
	if err != nil {
		t.Fatal(err)
	}
	verify := writeauthority.NewKeyRegistry()
	if err := verify.Register(writeauthority.KeyMaterial{KID: "gw-test", Issuer: writeauthority.IssuerGateway, Public: pub}); err != nil {
		t.Fatal(err)
	}
	verifier, err := writeauthority.NewVerifier(verify, writeauthority.FixedClock(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	return issuer, verifier
}

func mustIssue(t *testing.T, issuer *writeauthority.Issuer, in writeauthority.IssueInput) string {
	t.Helper()
	token, _, err := issuer.Issue(in)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func mustHash(t *testing.T, method, path, key string, body []byte, sum string, size *int64, uploadID, mime string) string {
	t.Helper()
	hash, err := writeauthority.HashRawBody(method, path, key, body, sum, size, uploadID, mime)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
