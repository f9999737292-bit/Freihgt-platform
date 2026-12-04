package writeauthorityissuer

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	gwmiddleware "github.com/freight-platform/api-gateway/internal/http/middleware"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestDisabledPassthrough(t *testing.T) {
	m, err := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, UnavailableAuthority{})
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
	pub, priv, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	_ = pub
	reg := writeauthority.NewKeyRegistry()
	_ = reg.Register(writeauthority.KeyMaterial{
		KID: "k1", Issuer: writeauthority.IssuerGateway, Public: priv.Public().(ed25519.PublicKey), Private: priv, SigningKey: true,
	})
	m, err := NewIssuerMiddleware(true, reg, nil, UnavailableAuthority{})
	if err != nil {
		t.Fatal(err)
	}
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next must not run")
	}))
	body := map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   uuid.NewString(),
		"owner_company_id":    uuid.NewString(),
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(raw)))
	req = req.WithContext(gwmiddleware.WithAuthContext(req.Context(), gwmiddleware.AuthContext{
		UserID: uuid.NewString(), TenantID: uuid.NewString(), AuthToken: "Bearer x",
	}))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code == http.StatusTeapot {
		t.Fatal("should fail closed")
	}
	if rr.Code < 400 {
		t.Fatalf("expected error status, got %d", rr.Code)
	}
}

func TestSigningRecoveryNotGranted(t *testing.T) {
	m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil)
	called := false
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+uuid.NewString()+"/signing-recovery", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if !called {
		t.Fatal("signing-recovery should pass to dedicated gate")
	}
}
