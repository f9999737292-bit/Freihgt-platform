package writeauthorityissuer

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/api-gateway/internal/companycontext"
	gwmiddleware "github.com/freight-platform/api-gateway/internal/http/middleware"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestDisabledPassthrough(t *testing.T) {
	m, err := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, UnavailableAuthority{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
			t.Fatal("grant must not be set when disabled")
		}
		w.WriteHeader(http.StatusTeapot)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(`{}`))
	req.Header.Set(writeauthority.HeaderWriteGrant, "spoofed")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if !called || rr.Code != http.StatusTeapot {
		t.Fatalf("passthrough failed code=%d called=%v", rr.Code, called)
	}
}

func TestMapCreateRequiresShipment(t *testing.T) {
	_, _, _, _, _, err := mapDocumentWrite(http.MethodPost, "/api/v1/documents", []byte(`{"related_entity_type":"TRANSPORT_ORDER"}`))
	if err == nil {
		t.Fatal("expected deny non-shipment parent")
	}
}

func TestMapDuplicateJSONRejected(t *testing.T) {
	_, _, _, _, _, err := mapDocumentWrite(http.MethodPost, "/api/v1/documents", []byte(`{"a":1,"a":2}`))
	if err == nil {
		t.Fatal("expected duplicate key reject")
	}
}

func TestEnabledFailClosedWithoutMembership(t *testing.T) {
	reg := mustRegistry(t)
	m, err := NewIssuerMiddleware(true, reg, nil, UnavailableAuthority{}, StaticPermissionAuthority{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next must not run")
	}))
	body := map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   uuid.NewString(),
		"owner_company_id":    uuid.NewString(),
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(raw)))
	req = withAuth(req, uuid.NewString(), uuid.NewString())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("expected error status, got %d", rr.Code)
	}
}

func TestSigningRecoveryNotGranted(t *testing.T) {
	m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, nil)
	called := false
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
			t.Fatal("signing-recovery must strip client grant")
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+uuid.NewString()+"/signing-recovery", nil)
	req.Header.Set(writeauthority.HeaderWriteGrant, "forged-grant")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if !called {
		t.Fatal("signing-recovery should pass to dedicated gate")
	}
}

func mustRegistry(t *testing.T) *writeauthority.KeyRegistry {
	t.Helper()
	_, priv, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	reg := writeauthority.NewKeyRegistry()
	if err := reg.Register(writeauthority.KeyMaterial{
		KID: "k1", Issuer: writeauthority.IssuerGateway, Public: priv.Public().(ed25519.PublicKey), Private: priv, SigningKey: true,
	}); err != nil {
		t.Fatal(err)
	}
	return reg
}

func withAuth(req *http.Request, userID, tenantID string) *http.Request {
	return req.WithContext(gwmiddleware.WithAuthContext(req.Context(), gwmiddleware.AuthContext{
		UserID: userID, TenantID: tenantID, AuthToken: "Bearer test",
	}))
}

func newIdentityClient(t *testing.T, handler http.HandlerFunc) *companycontext.IdentityClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return companycontext.NewIdentityClient(srv.Client(), srv.URL)
}
