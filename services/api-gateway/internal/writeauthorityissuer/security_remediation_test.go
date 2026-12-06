package writeauthorityissuer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/api-gateway/internal/routeauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

type allowShipmentAuthority struct{}

func (allowShipmentAuthority) ProveShipmentParent(_ context.Context, tenantID, shipmentID, companyID string) (ShipmentParentProof, error) {
	return ShipmentParentProof{ShipmentID: shipmentID, TenantID: tenantID, PartyCompanyIDs: []string{companyID}}, nil
}

type allowDocumentAuthority struct{}

func (allowDocumentAuthority) ProveDocumentWrite(context.Context, string, string, string, *string) error {
	return nil
}

func sevenOperations() []struct {
	name string
	op   writeauthority.Operation
	path func(docID, attID string) string
	body func(companyID string) string
} {
	return []struct {
		name string
		op   writeauthority.Operation
		path func(docID, attID string) string
		body func(companyID string) string
	}{
		{
			name: "document.create",
			op:   writeauthority.OpDocumentCreate,
			path: func(_, _ string) string { return "/api/v1/documents" },
			body: func(companyID string) string {
				b, _ := json.Marshal(map[string]any{
					"related_entity_type": "SHIPMENT",
					"related_entity_id":   uuid.NewString(),
					"owner_company_id":    companyID,
				})
				return string(b)
			},
		},
		{
			name: "document.file.upload",
			op:   writeauthority.OpDocumentFileUpload,
			path: func(docID, _ string) string { return "/api/v1/documents/" + docID + "/files" },
			body: func(companyID string) string {
				return `{"owner_company_id":"` + companyID + `"}`
			},
		},
		{
			name: "document.attachment.create",
			op:   writeauthority.OpDocumentAttachmentCreate,
			path: func(docID, _ string) string { return "/api/v1/documents/" + docID + "/attachments" },
			body: func(companyID string) string {
				return `{"owner_company_id":"` + companyID + `"}`
			},
		},
		{
			name: "document.attachment.finalize",
			op:   writeauthority.OpDocumentAttachmentFinalize,
			path: func(docID, attID string) string {
				return "/api/v1/documents/" + docID + "/attachments/" + attID + "/finalize"
			},
			body: func(companyID string) string {
				return `{"owner_company_id":"` + companyID + `"}`
			},
		},
		{
			name: "document.ready_for_signing",
			op:   writeauthority.OpDocumentReadyForSigning,
			path: func(docID, _ string) string { return "/api/v1/documents/" + docID + "/ready-for-signing" },
			body: func(companyID string) string {
				return `{"owner_company_id":"` + companyID + `"}`
			},
		},
		{
			name: "document.cancel",
			op:   writeauthority.OpDocumentCancel,
			path: func(docID, _ string) string { return "/api/v1/documents/" + docID + "/cancel" },
			body: func(companyID string) string {
				return `{"owner_company_id":"` + companyID + `"}`
			},
		},
		{
			name: "document.archive",
			op:   writeauthority.OpDocumentArchive,
			path: func(docID, _ string) string { return "/api/v1/documents/" + docID + "/archive" },
			body: func(companyID string) string {
				return `{"owner_company_id":"` + companyID + `"}`
			},
		},
	}
}

func TestA1_RBAC_AllSevenOperations_PermissionChecked(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	docID := uuid.NewString()
	attID := uuid.NewString()
	roleID := uuid.NewString()

	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/companies") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{
					"company_id": companyID, "company_type": "SHIPPER",
					"roles": []map[string]any{{"role_id": roleID, "code": "SHIPPER_ADMIN"}},
				}},
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	for _, tc := range sevenOperations() {
		t.Run("deny_without_permission_"+tc.name, func(t *testing.T) {
			reg := mustRegistry(t)
			m, err := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, StaticPermissionAuthority{}, allowDocumentAuthority{})
			if err != nil {
				t.Fatal(err)
			}
			issued := false
			h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				issued = r.Header.Get(writeauthority.HeaderWriteGrant) != ""
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodPost, tc.path(docID, attID), strings.NewReader(tc.body(companyID)))
			req = withAuth(req, userID, tenantID)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code < 400 {
				t.Fatalf("membership without permission must deny, got %d", rr.Code)
			}
			if issued {
				t.Fatal("grant must not be minted without permission")
			}
		})

		t.Run("allow_with_permission_"+tc.name, func(t *testing.T) {
			reg := mustRegistry(t)
			perms := StaticPermissionAuthority{
				userID + "|" + companyID + "|" + string(tc.op): true,
			}
			m, err := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, allowDocumentAuthority{})
			if err != nil {
				t.Fatal(err)
			}
			var gotGrant string
			h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotGrant = r.Header.Get(writeauthority.HeaderWriteGrant)
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest(http.MethodPost, tc.path(docID, attID), strings.NewReader(tc.body(companyID)))
			req = withAuth(req, userID, tenantID)
			req.Header.Set("Idempotency-Key", uuid.NewString())
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("expected mint success, got %d body=%s", rr.Code, rr.Body.String())
			}
			if gotGrant == "" {
				t.Fatal("expected trusted grant after RBAC pass")
			}
			if strings.Contains(rr.Body.String(), gotGrant) {
				t.Fatal("grant must not appear in response body")
			}
		})
	}
}

func TestA1_012_MissingCompanyMembershipDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	otherCompany := uuid.NewString()
	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{{
				"company_id": otherCompany, "company_type": "SHIPPER",
				"roles": []map[string]any{{"role_id": uuid.NewString(), "code": "SHIPPER_ADMIN"}},
			}},
		})
	})
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, nil)
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next") }))
	body, _ := json.Marshal(map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   uuid.NewString(),
		"owner_company_id":    companyID,
	})
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body))), userID, tenantID)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A1-012 expected deny, got %d", rr.Code)
	}
}

func TestA1_013_ForeignTenantDenied(t *testing.T) {
	userID := uuid.NewString()
	foreignTenant := uuid.NewString()
	companyID := uuid.NewString()
	// Identity returns empty memberships for foreign tenant query context.
	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	})
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, nil)
	called := false
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	body, _ := json.Marshal(map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   uuid.NewString(),
		"owner_company_id":    companyID,
	})
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body))), userID, foreignTenant)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if called || rr.Code < 400 {
		t.Fatalf("A1-013 foreign tenant must deny code=%d called=%v", rr.Code, called)
	}
}

func TestA1_014_PlatformAdminCrossCompanyDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		// PLATFORM_ADMIN has no ACTIVE membership in target company.
		_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	})
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, nil)
	h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next") }))
	body, _ := json.Marshal(map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   uuid.NewString(),
		"owner_company_id":    companyID,
	})
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body))), userID, tenantID)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code < 400 {
		t.Fatalf("A1-014 PLATFORM_ADMIN cross-company must deny, got %d", rr.Code)
	}
}

func TestA1_015_SpoofedIdentityHeadersDenied(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{{
				"company_id": companyID, "company_type": "SHIPPER",
				"roles": []map[string]any{{"role_id": uuid.NewString(), "code": "SHIPPER_ADMIN"}},
			}},
		})
	})
	reg := mustRegistry(t)
	perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
	m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, perms, nil)
	var gotUser, gotTenant string
	h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = r.Header.Get("X-User-ID")
		gotTenant = r.Header.Get("X-Tenant-ID")
		w.WriteHeader(http.StatusOK)
	}))
	body, _ := json.Marshal(map[string]any{
		"related_entity_type": "SHIPMENT",
		"related_entity_id":   uuid.NewString(),
		"owner_company_id":    companyID,
	})
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body))), userID, tenantID)
	req.Header.Set("X-User-ID", uuid.NewString())
	req.Header.Set("X-Tenant-ID", uuid.NewString())
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected success after strip, got %d", rr.Code)
	}
	if gotUser != userID || gotTenant != tenantID {
		t.Fatalf("spoofed headers must be replaced with verified auth context; got user=%s tenant=%s", gotUser, gotTenant)
	}
}

func TestA1_016_ResourceSubstitutionDenied(t *testing.T) {
	_, _, _, _, _, err := mapDocumentWrite(http.MethodPost, "/api/v1/documents/"+uuid.NewString()+"/cancel", []byte(`{"owner_company_id":"not-a-uuid"}`))
	if err == nil {
		t.Fatal("A1-016 invalid resource/company must deny")
	}
}

func TestA1_017_OperationSubstitutionDenied(t *testing.T) {
	_, _, _, _, _, err := mapDocumentWrite(http.MethodPost, "/api/v1/documents/"+uuid.NewString()+"/signing-sessions", []byte(`{"owner_company_id":"`+uuid.NewString()+`"}`))
	if err == nil {
		t.Fatal("A1-017 non-allowlisted operation must deny")
	}
}

func TestA1_027_HeaderAbuseMatrix(t *testing.T) {
	t.Run("get_strips_client_grant", func(t *testing.T) {
		m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, nil)
		h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
				t.Fatal("GET must strip client grant")
			}
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/v1/documents/"+uuid.NewString(), nil)
		req.Header.Set(writeauthority.HeaderWriteGrant, "forged")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("got %d", rr.Code)
		}
	})

	t.Run("duplicate_and_mixed_case_stripped", func(t *testing.T) {
		m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, nil)
		h := m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if vals := r.Header.Values(writeauthority.HeaderWriteGrant); len(vals) != 0 {
				t.Fatalf("expected strip, got %v", vals)
			}
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(`{}`))
		req.Header.Add("x-bintrans-write-grant", "a")
		req.Header.Add("X-Bintrans-Write-Grant", "b")
		req.Header.Add("X-BINTRANS-WRITE-GRANT", "c")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("got %d", rr.Code)
		}
	})

	t.Run("issuer_disabled_header_safe", func(t *testing.T) {
		m, _ := NewIssuerMiddleware(false, writeauthority.NewKeyRegistry(), nil, nil, nil, nil)
		h := ClientGrantStripMiddleware(m.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
				t.Fatal("disabled issuer must not forward client grant")
			}
			w.WriteHeader(http.StatusOK)
		})))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(`{}`))
		req.Header.Set(writeauthority.HeaderWriteGrant, "forged")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("got %d", rr.Code)
		}
	})

	t.Run("missing_jwt_no_grant", func(t *testing.T) {
		reg := mustRegistry(t)
		m, _ := NewIssuerMiddleware(true, reg, newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}), allowShipmentAuthority{}, StaticPermissionAuthority{}, nil)
		h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next") }))
		body, _ := json.Marshal(map[string]any{
			"related_entity_type": "SHIPMENT",
			"related_entity_id":   uuid.NewString(),
			"owner_company_id":    uuid.NewString(),
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body)))
		req.Header.Set(writeauthority.HeaderWriteGrant, "forged")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code < 400 {
			t.Fatalf("missing JWT must deny, got %d", rr.Code)
		}
	})

	t.Run("permission_denied_before_issue", func(t *testing.T) {
		userID := uuid.NewString()
		tenantID := uuid.NewString()
		companyID := uuid.NewString()
		identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{
					"company_id": companyID, "company_type": "SHIPPER",
					"roles": []map[string]any{{"role_id": uuid.NewString(), "code": "SHIPPER_ADMIN"}},
				}},
			})
		})
		reg := mustRegistry(t)
		m, _ := NewIssuerMiddleware(true, reg, identity, allowShipmentAuthority{}, StaticPermissionAuthority{}, nil)
		h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("must not mint") }))
		body, _ := json.Marshal(map[string]any{
			"related_entity_type": "SHIPMENT",
			"related_entity_id":   uuid.NewString(),
			"owner_company_id":    companyID,
		})
		req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body))), userID, tenantID)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code < 400 {
			t.Fatalf("permission deny must happen before Issue, got %d", rr.Code)
		}
	})

	t.Run("unrelated_downstream_strip_middleware", func(t *testing.T) {
		h := ClientGrantStripMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(writeauthority.HeaderWriteGrant) != "" {
				t.Fatal("unrelated route must not keep client grant")
			}
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodGet, "/api/v1/shipments", nil)
		req.Header.Set(writeauthority.HeaderWriteGrant, "forged")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("got %d", rr.Code)
		}
	})

	t.Run("create_resource_authority_fail_closed", func(t *testing.T) {
		userID := uuid.NewString()
		tenantID := uuid.NewString()
		companyID := uuid.NewString()
		identity := newIdentityClient(t, func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{
					"company_id": companyID, "company_type": "SHIPPER",
					"roles": []map[string]any{{"role_id": uuid.NewString(), "code": "SHIPPER_ADMIN"}},
				}},
			})
		})
		reg := mustRegistry(t)
		perms := StaticPermissionAuthority{userID + "|" + companyID + "|" + string(writeauthority.OpDocumentCreate): true}
		m, _ := NewIssuerMiddleware(true, reg, identity, UnavailableAuthority{}, perms, nil)
		h := m.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("MF-A1-001 must fail closed") }))
		body, _ := json.Marshal(map[string]any{
			"related_entity_type": "SHIPMENT",
			"related_entity_id":   uuid.NewString(),
			"owner_company_id":    companyID,
		})
		req := withAuth(httptest.NewRequest(http.MethodPost, "/api/v1/documents", strings.NewReader(string(body))), userID, tenantID)
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code < 400 {
			t.Fatalf("resource authority unavailable must deny mint, got %d", rr.Code)
		}
	})
}

func TestPermissionForOperationCoversSeven(t *testing.T) {
	for _, op := range []writeauthority.Operation{
		writeauthority.OpDocumentCreate,
		writeauthority.OpDocumentFileUpload,
		writeauthority.OpDocumentAttachmentCreate,
		writeauthority.OpDocumentAttachmentFinalize,
		writeauthority.OpDocumentReadyForSigning,
		writeauthority.OpDocumentCancel,
		writeauthority.OpDocumentArchive,
	} {
		perm, ok := permissionForOperation(op)
		if !ok || perm != string(op) {
			t.Fatalf("operation %s must map to itself as permission, got %q ok=%v", op, perm, ok)
		}
	}
	if _, ok := permissionForOperation(writeauthority.Operation("document.unknown")); ok {
		t.Fatal("unknown operation must not map")
	}
}

func TestIdentityPermissionAuthorityMembershipWithoutPermission(t *testing.T) {
	userID := uuid.NewString()
	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	roleID := uuid.NewString()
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
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	auth := NewIdentityPermissionAuthority(identity)
	ok, err := auth.HasPermission(context.Background(), routeauth.RequestContext{
		TenantID: tenantID, UserID: userID, AuthToken: "Bearer x",
	}, userID, companyID, string(writeauthority.OpDocumentCreate))
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("membership without role_permissions must deny")
	}
}
