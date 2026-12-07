package writeauthorityissuer

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/api-gateway/internal/companycontext"
	"github.com/freight-platform/api-gateway/internal/routeauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestA2A_001_ValidParentProofPermitsGrantIssuance(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	identity := membershipIdentity(t, companyID, uuid.NewString())
	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		assertInternalAuth(t, r, "internal-secret", tenantID)
		writeParentOK(w, shipmentID, tenantID, companyID, "IN_TRANSIT")
	})
	client := NewShipmentAuthorityClient(shipment.Client(), shipment.URL, "internal-secret")
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	m, err := NewIssuerMiddleware(true, reg, identity, client, perms, nil)
	if err != nil {
		t.Fatal(err)
	}
	var gotGrant string
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotGrant = r.Header.Get(writeauthority.HeaderWriteGrant)
		w.WriteHeader(http.StatusOK)
	}))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(createBody(shipmentID, companyID))), userID, tenantID)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || gotGrant == "" {
		t.Fatalf("A2A-001 expected grant issuance code=%d grant=%q body=%s", rr.Code, gotGrant, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), gotGrant) {
		t.Fatal("grant must not appear in public response body")
	}
}

func TestA2A_002_ForeignShipmentDenied(t *testing.T) {
	assertCreateDenied(t, "A2A-002", http.StatusForbidden, func(shipmentID, tenantID, companyID string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "FORBIDDEN", "reason": "authority_denied"})
		}
	})
}

func TestA2A_003_ForeignCompanyDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	otherParty := uuid.NewString()
	shipmentID := uuid.NewString()
	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeParentOK(w, shipmentID, tenantID, otherParty, "IN_TRANSIT")
	})
	assertCreateDeniedWith(t, "A2A-003", userID, tenantID, companyID, shipmentID, shipment, http.StatusForbidden)
}

func TestA2A_004_ForeignTenantDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	foreignTenant := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeParentOK(w, shipmentID, foreignTenant, companyID, "IN_TRANSIT")
	})
	assertCreateDeniedWith(t, "A2A-004", userID, tenantID, companyID, shipmentID, shipment, http.StatusForbidden)
}

func TestA2A_005_MismatchedResponseIdentifiersDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeParentOK(w, uuid.NewString(), tenantID, companyID, "IN_TRANSIT")
	})
	assertCreateDeniedWith(t, "A2A-005", userID, tenantID, companyID, shipmentID, shipment, http.StatusForbidden)
}

func TestA2A_006_CancelledDeletedShipmentDenied(t *testing.T) {
	for _, status := range []string{"CANCELLED", "DELETED", "cancelled", "deleted"} {
		status := status
		t.Run(status, func(t *testing.T) {
			userID := uuid.NewString()
			tenantID := uuid.NewString()
			companyID := uuid.NewString()
			shipmentID := uuid.NewString()
			shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
				writeParentOK(w, shipmentID, tenantID, companyID, status)
			})
			assertCreateDeniedWith(t, "A2A-006", userID, tenantID, companyID, shipmentID, shipment, http.StatusForbidden)
		})
	}
}

func TestA2A_007_AuthorityUnavailableDenied(t *testing.T) {
	assertCreateDenied(t, "A2A-007", http.StatusServiceUnavailable, func(shipmentID, tenantID, companyID string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	t.Run("invalid_json", func(t *testing.T) {
		userID := uuid.NewString()
		tenantID := uuid.NewString()
		companyID := uuid.NewString()
		shipmentID := uuid.NewString()
		shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{not-json`))
		})
		assertCreateDeniedWith(t, "A2A-007-json", userID, tenantID, companyID, shipmentID, shipment, http.StatusServiceUnavailable)
	})
	t.Run("timeout", func(t *testing.T) {
		userID := uuid.NewString()
		tenantID := uuid.NewString()
		companyID := uuid.NewString()
		shipmentID := uuid.NewString()
		identity := membershipIdentity(t, companyID, uuid.NewString())
		shipment := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
			writeParentOK(w, shipmentID, tenantID, companyID, "IN_TRANSIT")
		}))
		t.Cleanup(shipment.Close)
		client := NewShipmentAuthorityClient(&http.Client{Timeout: 20 * time.Millisecond}, shipment.URL, "internal-secret")
		reg := mustRegistry(t)
		perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
		m, _ := NewIssuerMiddleware(true, reg, identity, client, perms, nil)
		h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("timeout must deny") }))
		req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(createBody(shipmentID, companyID))), userID, tenantID)
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code < 400 {
			t.Fatalf("A2A-007 timeout must deny, got %d", rr.Code)
		}
	})
}

func TestA2A_008_PermissionServiceUnavailableDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	roleID := uuid.NewString()
	shipmentID := uuid.NewString()
	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/companies"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{
					"company_id": companyID, "company_type": "SHIPPER",
					"roles": []map[string]any{{"role_id": roleID, "code": "SHIPPER_ADMIN"}},
				}},
			})
		case strings.Contains(r.URL.Path, "/permissions"):
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	auth := NewIdentityPermissionAuthority(identity)
	ok, err := auth.HasPermission(context.Background(), routeauth.RequestContext{
		TenantID: tenantID, UserID: userID, AuthToken: "Bearer x",
	}, userID, companyID, string(writeauthority.OpDocumentCreate))
	if ok || !errors.Is(err, ErrPermissionAuthorityUnavailable) {
		t.Fatalf("A2A-008 ListRolePermissions outage must fail closed unavailable; ok=%v err=%v", ok, err)
	}

	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeParentOK(w, shipmentID, tenantID, companyID, "IN_TRANSIT")
	})
	client := NewShipmentAuthorityClient(shipment.Client(), shipment.URL, "internal-secret")
	reg := mustRegistry(t)
	m, _ := NewIssuerMiddleware(true, reg, identity, client, auth, nil)
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("A2A-008 must not mint") }))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(createBody(shipmentID, companyID))), userID, tenantID)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A2A-008 expected deny, got %d", rr.Code)
	}
}

func TestA2A_009_MembershipWithoutPermissionDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	identity := membershipIdentity(t, companyID, uuid.NewString())
	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("permission deny must happen before shipment authority")
	})
	client := NewShipmentAuthorityClient(shipment.Client(), shipment.URL, "internal-secret")
	reg := mustRegistry(t)
	m, _ := NewIssuerMiddleware(true, reg, identity, client, StaticPermissionAuthority{}, nil)
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next") }))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(createBody(shipmentID, companyID))), userID, tenantID)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A2A-009 expected deny, got %d", rr.Code)
	}
}

func TestA2A_010_RedirectDoesNotForwardCredentials(t *testing.T) {
	t.Parallel()
	var forbidden atomic.Int32
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forbidden.Add(1)
		if r.Header.Get("X-Internal-Service-Token") != "" || r.Header.Get("X-Tenant-ID") != "" {
			t.Errorf("foreign redirect received credentials")
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(foreign.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, foreign.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(origin.Close)

	client := NewShipmentAuthorityClient(&http.Client{}, origin.URL, "internal-secret")
	_, err := client.ProveShipmentParent(context.Background(), uuid.NewString(), uuid.NewString(), uuid.NewString())
	if !errors.Is(err, ErrResourceAuthorityUnavailable) {
		t.Fatalf("A2A-010 expected unavailable on redirect reject, got %v", err)
	}
	if forbidden.Load() != 0 {
		t.Fatalf("A2A-010 foreign host must not be contacted, hits=%d", forbidden.Load())
	}
}

func TestA2A_011_ClientSuppliedGrantStripped(t *testing.T) {
	m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, nil)
	h := ClientGrantStripMiddleware(m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
			t.Fatal("A2A-011 client grant must be stripped")
		}
		w.WriteHeader(http.StatusOK)
	})))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(`{}`))
	req.Header.Set(writeauthority.HeaderWriteGrant, "forged-grant")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("A2A-011 got %d", rr.Code)
	}
}

func TestA2A_012_DisabledRuntimeRemainsSafe(t *testing.T) {
	m, err := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, NewShipmentAuthorityClient(nil, "http://example.invalid", "tok"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
			t.Fatal("disabled runtime must not mint")
		}
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(createBody(uuid.NewString(), uuid.NewString())))
	req.Header.Set(writeauthority.HeaderWriteGrant, "spoof")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if !called || rr.Code != http.StatusOK {
		t.Fatalf("A2A-012 disabled passthrough failed code=%d called=%v", rr.Code, called)
	}
}

func TestA2A_013_DocumentResourceSubstitutionDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	docID := uuid.NewString()
	identity := membershipIdentity(t, companyID, uuid.NewString())
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCancel): true}
	// Shipment parent allow must not authorize document.cancel.
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, UnavailableDocumentAuthority{})
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("A2A-013 must deny without document authority") }))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+docID+"/cancel", strings.NewReader(`{"owner_company_id":"`+companyID+`"}`)), userID, tenantID)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A2A-013 expected document-resource deny, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "document resource authority") {
		t.Fatalf("A2A-013 must name document resource dependency, body=%s", rr.Body.String())
	}
}

func TestA2A_014_PreviousA1SecurityRegressionPass(t *testing.T) {
	t.Run("platform_admin_cross_company", TestA1_014_PlatformAdminCrossCompanyDenied)
	t.Run("spoofed_identity_headers", TestA1_015_SpoofedIdentityHeadersDenied)
	t.Run("header_abuse", TestA1_027_HeaderAbuseMatrix)
	t.Run("seven_ops_permission", TestA1_RBAC_AllSevenOperations_PermissionChecked)
}

func createBody(shipmentID, companyID string) string {
	b, _ := json.Marshal(map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   shipmentID,
		"owner_company_id":    companyID,
	})
	return string(b)
}

func membershipIdentity(t *testing.T, companyID, roleID string) *companycontext.IdentityClient {
	t.Helper()
	return newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{{
				"company_id": companyID, "company_type": "SHIPPER",
				"roles": []map[string]any{{"role_id": roleID, "code": "SHIPPER_ADMIN"}},
			}},
		})
	})
}

func shipmentAuthorityServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func writeParentOK(w http.ResponseWriter, shipmentID, tenantID, companyID, status string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"shipment_id":       shipmentID,
		"tenant_id":         tenantID,
		"party_company_ids": []string{companyID},
		"shipment_status":   status,
		"authority":         "parent_shipment",
	})
}

func assertInternalAuth(t *testing.T, r *http.Request, token, tenantID string) {
	t.Helper()
	if r.Header.Get("X-Internal-Service-Token") != token {
		t.Fatalf("expected configured internal token")
	}
	if r.Header.Get("X-Tenant-ID") != tenantID {
		t.Fatalf("expected verified tenant, got %q", r.Header.Get("X-Tenant-ID"))
	}
	if r.Header.Get("X-User-ID") != "" || r.Header.Get("X-Company-ID") != "" {
		t.Fatal("must not forward untrusted subject/company headers to shipment authority")
	}
}

func assertCreateDenied(t *testing.T, label string, wantStatus int, handler func(shipmentID, tenantID, companyID string) http.HandlerFunc) {
	t.Helper()
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	shipment := shipmentAuthorityServer(t, handler(shipmentID, tenantID, companyID))
	assertCreateDeniedWith(t, label, userID, tenantID, companyID, shipmentID, shipment, wantStatus)
}

func assertCreateDeniedWith(t *testing.T, label, userID, tenantID, companyID, shipmentID string, shipment *httptest.Server, wantStatus int) {
	t.Helper()
	identity := membershipIdentity(t, companyID, uuid.NewString())
	client := NewShipmentAuthorityClient(shipment.Client(), shipment.URL, "internal-secret")
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	m, err := NewIssuerMiddleware(true, reg, identity, client, perms, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatalf("%s must not mint", label) }))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(createBody(shipmentID, companyID))), userID, tenantID)
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("%s expected deny (want around %d), got %d body=%s", label, wantStatus, rr.Code, rr.Body.String())
	}
}
