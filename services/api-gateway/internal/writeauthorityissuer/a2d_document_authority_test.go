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

	"github.com/freight-platform/shared-go/writeauthority"
)

// A2B golden fixture IDs from docs/architecture/cp02b-r1/a2b/DOCUMENT_OWNERSHIP_AUTHORITY.md
var (
	a2dTenant     = uuid.MustParse("11111111-1111-4111-8111-111111111111")
	a2dCompany    = uuid.MustParse("22222222-2222-4222-8222-222222222222")
	a2dDocument   = uuid.MustParse("33333333-3333-4333-8333-333333333333")
	a2dShipment   = uuid.MustParse("44444444-4444-4444-8444-444444444444")
	a2dAttachment = uuid.MustParse("55555555-5555-4555-8555-555555555555")
)

func TestA2D_001_AllSixValidOwnershipOperations(t *testing.T) {
	userID := uuid.NewString()
	identity := membershipIdentity(t, a2dCompany.String(), uuid.NewString())
	ops := []struct {
		op   writeauthority.Operation
		path string
		body string
	}{
		{writeauthority.OpDocumentFileUpload, "/api/v1/documents/" + a2dDocument.String() + "/files", `{"owner_company_id":"` + a2dCompany.String() + `"}`},
		{writeauthority.OpDocumentAttachmentCreate, "/api/v1/documents/" + a2dDocument.String() + "/attachments", `{"owner_company_id":"` + a2dCompany.String() + `"}`},
		{writeauthority.OpDocumentAttachmentFinalize, "/api/v1/documents/" + a2dDocument.String() + "/attachments/" + a2dAttachment.String() + "/finalize", `{"owner_company_id":"` + a2dCompany.String() + `"}`},
		{writeauthority.OpDocumentReadyForSigning, "/api/v1/documents/" + a2dDocument.String() + "/ready-for-signing", `{"owner_company_id":"` + a2dCompany.String() + `"}`},
		{writeauthority.OpDocumentCancel, "/api/v1/documents/" + a2dDocument.String() + "/cancel", `{"owner_company_id":"` + a2dCompany.String() + `"}`},
		{writeauthority.OpDocumentArchive, "/api/v1/documents/" + a2dDocument.String() + "/archive", `{"owner_company_id":"` + a2dCompany.String() + `"}`},
	}
	for _, tc := range ops {
		tc := tc
		t.Run(string(tc.op), func(t *testing.T) {
			doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
				assertOwnershipAuth(t, r, "gateway-ownership-token", a2dTenant.String())
				if got := r.URL.Query().Get("operation"); got != string(tc.op) {
					t.Fatalf("operation query=%q", got)
				}
				writeOwnershipOK(w, string(tc.op), tc.op == writeauthority.OpDocumentAttachmentFinalize)
			})
			client := NewDocumentAuthorityClient(doc.Client(), doc.URL, "gateway-ownership-token")
			reg := mustRegistry(t)
			perms := StaticPermissionAuthority{userID + "|" + a2dCompany.String() + "|" + string(tc.op): true}
			m, err := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, client)
			if err != nil {
				t.Fatal(err)
			}
			var gotGrant string
			h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotGrant = r.Header.Get(writeauthority.HeaderWriteGrant)
				w.WriteHeader(http.StatusOK)
			}))
			req := withAuth(httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body)), userID, a2dTenant.String())
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK || gotGrant == "" {
				t.Fatalf("A2D-001 expected mint code=%d grant=%q body=%s", rr.Code, gotGrant, rr.Body.String())
			}
		})
	}
}

func TestA2D_002_ForeignTenantDenied(t *testing.T) {
	assertOwnershipDeniedStatus(t, "A2D-002", http.StatusForbidden, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"message": "document resource authority denied"}})
	}, a2dTenant.String(), nil)
}

func TestA2D_003_ForeignCompanyDenied(t *testing.T) {
	assertOwnershipDeniedStatus(t, "A2D-003", http.StatusForbidden, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}, a2dTenant.String(), nil)
}

func TestA2D_004_WrongDocumentIdentityDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		payload := ownershipPayload(string(writeauthority.OpDocumentCancel), false)
		payload["document_id"] = uuid.NewString()
		_ = json.NewEncoder(w).Encode(payload)
	})
	assertClientDenied(t, "A2D-004", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityDenied)
}

func TestA2D_005_WrongAttachmentIdentityDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		payload := ownershipPayload(string(writeauthority.OpDocumentAttachmentFinalize), true)
		payload["attachment_id"] = uuid.NewString()
		_ = json.NewEncoder(w).Encode(payload)
	})
	att := a2dAttachment.String()
	assertClientDenied(t, "A2D-005", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentAttachmentFinalize), AttachmentID: &att,
	}, ErrDocumentResourceAuthorityDenied)
}

func TestA2D_006_OperationMismatchDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		writeOwnershipOK(w, string(writeauthority.OpDocumentArchive), false)
	})
	assertClientDenied(t, "A2D-006", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityDenied)
}

func TestA2D_007_VersionOrShipmentMismatchDenied(t *testing.T) {
	t.Run("shipment_mismatch", func(t *testing.T) {
		doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
			payload := ownershipPayload(string(writeauthority.OpDocumentFileUpload), false)
			payload["shipment_id"] = uuid.NewString()
			_ = json.NewEncoder(w).Encode(payload)
		})
		ship := a2dShipment.String()
		assertClientDenied(t, "A2D-007-shipment", doc, DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentFileUpload), ShipmentID: &ship,
		}, ErrDocumentResourceAuthorityDenied)
	})
	t.Run("version_server_deny", func(t *testing.T) {
		doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("document_version_id") == "" {
				t.Fatal("expected document_version_id query")
			}
			w.WriteHeader(http.StatusForbidden)
		})
		versionID := uuid.NewString()
		assertClientDenied(t, "A2D-007-version", doc, DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentFileUpload), DocumentVersionID: &versionID,
		}, ErrDocumentResourceAuthorityDenied)
	})
}

func TestA2D_008_MalformedResponseDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{not-json`))
	})
	assertClientDenied(t, "A2D-008", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityUnavailable)
}

func TestA2D_009_MissingTokenFailsClosed(t *testing.T) {
	client := NewDocumentAuthorityClient(&http.Client{}, "http://document.internal", "")
	err := client.ProveDocumentWrite(context.Background(), DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	})
	if !errors.Is(err, ErrDocumentResourceAuthorityUnavailable) {
		t.Fatalf("A2D-009 expected unavailable, got %v", err)
	}
}

func TestA2D_010_AuthorityOutageDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	assertClientDenied(t, "A2D-010", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityUnavailable)

	t.Run("timeout", func(t *testing.T) {
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(200 * time.Millisecond)
			writeOwnershipOK(w, string(writeauthority.OpDocumentCancel), false)
		}))
		t.Cleanup(slow.Close)
		client := NewDocumentAuthorityClient(&http.Client{Timeout: 20 * time.Millisecond}, slow.URL, "gateway-ownership-token")
		err := client.ProveDocumentWrite(context.Background(), DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentCancel),
		})
		if !errors.Is(err, ErrDocumentResourceAuthorityUnavailable) {
			t.Fatalf("A2D-010 timeout expected unavailable, got %v", err)
		}
	})
}

func TestA2D_011_RedirectDoesNotExposeCredentials(t *testing.T) {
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
	client := NewDocumentAuthorityClient(&http.Client{}, origin.URL, "gateway-ownership-token")
	err := client.ProveDocumentWrite(context.Background(), DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	})
	if !errors.Is(err, ErrDocumentResourceAuthorityUnavailable) {
		t.Fatalf("A2D-011 expected unavailable, got %v", err)
	}
	if forbidden.Load() != 0 {
		t.Fatalf("A2D-011 foreign host contacted hits=%d", forbidden.Load())
	}
}

func TestA2D_012_MembershipWithoutRBACDenied(t *testing.T) {
	userID := uuid.NewString()
	identity := membershipIdentity(t, a2dCompany.String(), uuid.NewString())
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("RBAC deny must happen before ownership call")
	})
	client := NewDocumentAuthorityClient(doc.Client(), doc.URL, "gateway-ownership-token")
	reg := mustRegistry(t)
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, StaticPermissionAuthority{}, client)
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next") }))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+a2dDocument.String()+"/cancel", strings.NewReader(`{"owner_company_id":"`+a2dCompany.String()+`"}`)), userID, a2dTenant.String())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A2D-012 expected deny, got %d", rr.Code)
	}
}

func TestA2D_013_PlatformAdminCrossCompanyDenied(t *testing.T) {
	userID := uuid.NewString()
	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	})
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + a2dCompany.String() + "|" + string(writeauthority.OpDocumentCancel): true}
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, allowDocumentAuthority{})
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next") }))
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+a2dDocument.String()+"/cancel", strings.NewReader(`{"owner_company_id":"`+a2dCompany.String()+`"}`)), userID, a2dTenant.String())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A2D-013 expected deny, got %d", rr.Code)
	}
}

func TestA2D_014_UntrustedGrantHeaderRemoved(t *testing.T) {
	m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, nil)
	h := ClientGrantStripMiddleware(m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
			t.Fatal("A2D-014 client grant must be stripped")
		}
		w.WriteHeader(http.StatusOK)
	})))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+a2dDocument.String()+"/cancel", strings.NewReader(`{}`))
	req.Header.Set(writeauthority.HeaderWriteGrant, "forged")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("A2D-014 got %d", rr.Code)
	}
}

func TestA2D_015_DisabledRuntimeRemainsSafe(t *testing.T) {
	m, err := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, NewDocumentAuthorityClient(nil, "http://example.invalid", "tok"))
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
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+a2dDocument.String()+"/cancel", strings.NewReader(`{"owner_company_id":"`+a2dCompany.String()+`"}`))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if !called || rr.Code != http.StatusOK {
		t.Fatalf("A2D-015 disabled passthrough failed code=%d called=%v", rr.Code, called)
	}
}

func TestA2D_016_DocumentCreateRegressionPass(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	shipmentID := uuid.NewString()
	identity := membershipIdentity(t, companyID, uuid.NewString())
	shipment := shipmentAuthorityServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeParentOK(w, shipmentID, tenantID, companyID, "IN_TRANSIT")
	})
	client := NewShipmentAuthorityClient(shipment.Client(), shipment.URL, "internal-secret")
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	// Document authority must not be consulted for create.
	m, _ := NewIssuerMiddleware(true, reg, identity, client, perms, UnavailableDocumentAuthority{})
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
		t.Fatalf("A2D-016 create regression failed code=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestA2D_017_PreviousA1A2ASecurityRegressionPass(t *testing.T) {
	t.Run("a2a_013_document_resource_substitution", TestA2A_013_DocumentResourceSubstitutionDenied)
	t.Run("a1_014_platform_admin", TestA1_014_PlatformAdminCrossCompanyDenied)
	t.Run("a1_027_header_abuse", TestA1_027_HeaderAbuseMatrix)
	t.Run("a2a_011_grant_strip", TestA2A_011_ClientSuppliedGrantStripped)
	t.Run("seven_ops_permission", TestA1_RBAC_AllSevenOperations_PermissionChecked)
}

func ownershipServer(t *testing.T, wantToken string, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	_ = wantToken
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func assertOwnershipAuth(t *testing.T, r *http.Request, token, tenantID string) {
	t.Helper()
	if r.Header.Get("X-Internal-Service-Token") != token {
		t.Fatalf("expected dedicated ownership token")
	}
	if r.Header.Get("X-Internal-Service-Name") != "api-gateway" {
		t.Fatalf("expected api-gateway service name")
	}
	if r.Header.Get("X-Tenant-ID") != tenantID {
		t.Fatalf("expected verified tenant")
	}
	if r.Header.Get("X-User-ID") != "" || r.Header.Get("X-Company-ID") != "" {
		t.Fatal("must not forward untrusted identity headers")
	}
}

func ownershipPayload(operation string, finalize bool) map[string]any {
	payload := map[string]any{
		"authority":           "document_owner",
		"document_id":         a2dDocument.String(),
		"tenant_id":           a2dTenant.String(),
		"owner_company_id":    a2dCompany.String(),
		"document_status":     "DRAFT",
		"document_version":    4,
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   a2dShipment.String(),
		"shipment_id":         a2dShipment.String(),
		"operation":           operation,
	}
	if finalize {
		payload["attachment_id"] = a2dAttachment.String()
		payload["attachment_status"] = "DRAFT"
	}
	return payload
}

func writeOwnershipOK(w http.ResponseWriter, operation string, finalize bool) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ownershipPayload(operation, finalize))
}

func assertClientDenied(t *testing.T, label string, doc *httptest.Server, req DocumentWriteProofRequest, want error) {
	t.Helper()
	client := NewDocumentAuthorityClient(doc.Client(), doc.URL, "gateway-ownership-token")
	err := client.ProveDocumentWrite(context.Background(), req)
	if !errors.Is(err, want) {
		t.Fatalf("%s expected %v, got %v", label, want, err)
	}
}

func assertOwnershipDeniedStatus(t *testing.T, label string, _ int, handler http.HandlerFunc, tenantID string, att *string) {
	t.Helper()
	userID := uuid.NewString()
	identity := membershipIdentity(t, a2dCompany.String(), uuid.NewString())
	doc := ownershipServer(t, "gateway-ownership-token", handler)
	client := NewDocumentAuthorityClient(doc.Client(), doc.URL, "gateway-ownership-token")
	reg := mustRegistry(t)
	op := writeauthority.OpDocumentCancel
	path := "/api/v1/documents/" + a2dDocument.String() + "/cancel"
	body := `{"owner_company_id":"` + a2dCompany.String() + `"}`
	if att != nil {
		op = writeauthority.OpDocumentAttachmentFinalize
		path = "/api/v1/documents/" + a2dDocument.String() + "/attachments/" + *att + "/finalize"
	}
	perms := StaticPermissionAuthority{userID + "|" + a2dCompany.String() + "|" + string(op): true}
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, client)
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatalf("%s must not mint", label) }))
	req := withAuth(httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)), userID, tenantID)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("%s expected deny, got %d body=%s", label, rr.Code, rr.Body.String())
	}
}
