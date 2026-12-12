package writeauthorityissuer

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/freight-platform/shared-go/writeauthority"
)

func TestR1_001_DuplicateTenantIDDenied(t *testing.T) {
	assertStrictJSONDenied(t, "R1-001", `{
		"authority":"document_owner",
		"document_id":"`+a2dDocument.String()+`",
		"tenant_id":"`+a2dTenant.String()+`",
		"tenant_id":"`+a2dTenant.String()+`",
		"owner_company_id":"`+a2dCompany.String()+`",
		"document_status":"DRAFT",
		"document_version":1,
		"operation":"document.cancel"
	}`)
}

func TestR1_002_DuplicateOperationDenied(t *testing.T) {
	assertStrictJSONDenied(t, "R1-002", `{
		"authority":"document_owner",
		"document_id":"`+a2dDocument.String()+`",
		"tenant_id":"`+a2dTenant.String()+`",
		"owner_company_id":"`+a2dCompany.String()+`",
		"document_status":"DRAFT",
		"document_version":1,
		"operation":"document.cancel",
		"operation":"document.archive"
	}`)
}

func TestR1_003_DuplicateOwnerCompanyIDDenied(t *testing.T) {
	assertStrictJSONDenied(t, "R1-003", `{
		"authority":"document_owner",
		"document_id":"`+a2dDocument.String()+`",
		"tenant_id":"`+a2dTenant.String()+`",
		"owner_company_id":"`+a2dCompany.String()+`",
		"owner_company_id":"`+a2dCompany.String()+`",
		"document_status":"DRAFT",
		"document_version":1,
		"operation":"document.cancel"
	}`)
}

func TestR1_004_DuplicateResourceIdentifiersDenied(t *testing.T) {
	assertStrictJSONDenied(t, "R1-004", `{
		"authority":"document_owner",
		"document_id":"`+a2dDocument.String()+`",
		"document_id":"`+a2dDocument.String()+`",
		"tenant_id":"`+a2dTenant.String()+`",
		"owner_company_id":"`+a2dCompany.String()+`",
		"document_status":"DRAFT",
		"document_version":1,
		"operation":"document.cancel"
	}`)
}

func TestR1_005_CaseVariantAmbiguousResponseKeysDenied(t *testing.T) {
	assertStrictJSONDenied(t, "R1-005", `{
		"authority":"document_owner",
		"document_id":"`+a2dDocument.String()+`",
		"tenant_id":"`+a2dTenant.String()+`",
		"Tenant_ID":"`+a2dTenant.String()+`",
		"owner_company_id":"`+a2dCompany.String()+`",
		"document_status":"DRAFT",
		"document_version":1,
		"operation":"document.cancel"
	}`)
}

func TestR1_006_MalformedTrailingJSONDenied(t *testing.T) {
	assertStrictJSONDenied(t, "R1-006-malformed", `{not-json`)
	base := ownershipPayloadJSON("document.cancel", false)
	assertStrictJSONDenied(t, "R1-006-trailing", base+` {"x":1}`)
}

func TestR1_007_OversizedResponseDenied(t *testing.T) {
	pad := strings.Repeat("a", maxDocumentAuthBody+8)
	body := `{"authority":"document_owner","document_id":"` + a2dDocument.String() + `","tenant_id":"` + a2dTenant.String() + `","owner_company_id":"` + a2dCompany.String() + `","document_status":"DRAFT","document_version":1,"operation":"document.cancel","pad":"` + pad + `"}`
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	})
	assertClientDenied(t, "R1-007", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityUnavailable)
}

func TestR1_008_EmptyDocumentStatusDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		payload := ownershipPayload(string(writeauthority.OpDocumentCancel), false)
		payload["document_status"] = ""
		_ = json.NewEncoder(w).Encode(payload)
	})
	assertClientDenied(t, "R1-008", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityDenied)
}

func TestR1_009_IncorrectAttachmentStatusDenied(t *testing.T) {
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		payload := ownershipPayload(string(writeauthority.OpDocumentAttachmentFinalize), true)
		payload["attachment_status"] = "FINALIZED"
		_ = json.NewEncoder(w).Encode(payload)
	})
	att := a2dAttachment.String()
	assertClientDenied(t, "R1-009", doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentAttachmentFinalize), AttachmentID: &att,
	}, ErrDocumentResourceAuthorityDenied)
}

func TestR1_015_AllSevenAndPreviousRegressionsPreserved(t *testing.T) {
	t.Run("a2d_001", TestA2D_001_AllSixValidOwnershipOperations)
	t.Run("a2d_016_create", TestA2D_016_DocumentCreateRegressionPass)
	t.Run("a2d_017", TestA2D_017_PreviousA1A2ASecurityRegressionPass)
	t.Run("permission_seven", TestPermissionForOperationCoversSeven)
}

func TestA2D_LOW003_NegativeResponseMatrix(t *testing.T) {
	t.Run("missing_required_field", func(t *testing.T) {
		assertStrictJSONDenied(t, "missing-operation", `{
			"authority":"document_owner",
			"document_id":"`+a2dDocument.String()+`",
			"tenant_id":"`+a2dTenant.String()+`",
			"owner_company_id":"`+a2dCompany.String()+`",
			"document_status":"DRAFT",
			"document_version":1
		}`)
	})
	t.Run("contradictory_operation", func(t *testing.T) {
		doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
			writeOwnershipOK(w, string(writeauthority.OpDocumentArchive), false)
		})
		assertClientDenied(t, "contradictory-op", doc, DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentCancel),
		}, ErrDocumentResourceAuthorityDenied)
	})
	t.Run("malformed_authority", func(t *testing.T) {
		doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
			payload := ownershipPayload(string(writeauthority.OpDocumentCancel), false)
			payload["authority"] = "parent_shipment"
			_ = json.NewEncoder(w).Encode(payload)
		})
		assertClientDenied(t, "bad-authority", doc, DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentCancel),
		}, ErrDocumentResourceAuthorityDenied)
	})
	t.Run("contradictory_shipment", func(t *testing.T) {
		doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
			payload := ownershipPayload(string(writeauthority.OpDocumentFileUpload), false)
			payload["shipment_id"] = "99999999-9999-4999-8999-999999999999"
			_ = json.NewEncoder(w).Encode(payload)
		})
		ship := a2dShipment.String()
		assertClientDenied(t, "bad-shipment", doc, DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentFileUpload), ShipmentID: &ship,
		}, ErrDocumentResourceAuthorityDenied)
	})
	t.Run("unexpected_attachment_fields", func(t *testing.T) {
		doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
			payload := ownershipPayload(string(writeauthority.OpDocumentCancel), false)
			payload["attachment_id"] = a2dAttachment.String()
			payload["attachment_status"] = "DRAFT"
			_ = json.NewEncoder(w).Encode(payload)
		})
		assertClientDenied(t, "unexpected-att", doc, DocumentWriteProofRequest{
			TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
			Operation: string(writeauthority.OpDocumentCancel),
		}, ErrDocumentResourceAuthorityDenied)
	})
	t.Run("status_presence_only_cancelled_archived_unknown", func(t *testing.T) {
		// Gateway requires non-empty document_status; operation×status matrix stays Document Service owned.
		for _, status := range []string{"CANCELLED", "ARCHIVED", "TOTALLY_UNKNOWN"} {
			status := status
			t.Run(status, func(t *testing.T) {
				doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
					payload := ownershipPayload(string(writeauthority.OpDocumentCancel), false)
					payload["document_status"] = status
					_ = json.NewEncoder(w).Encode(payload)
				})
				client := NewDocumentAuthorityClient(doc.Client(), doc.URL, "gateway-ownership-token")
				err := client.ProveDocumentWrite(context.Background(), DocumentWriteProofRequest{
					TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
					Operation: string(writeauthority.OpDocumentCancel),
				})
				// Non-empty status with matching ids is accepted at gateway; DS owns eligibility.
				if err != nil {
					t.Fatalf("gateway must not invent status matrix deny for %s: %v", status, err)
				}
			})
		}
	})
}

func ownershipPayloadJSON(operation string, finalize bool) string {
	b, _ := json.Marshal(ownershipPayload(operation, finalize))
	return string(b)
}

func assertStrictJSONDenied(t *testing.T, label, body string) {
	t.Helper()
	doc := ownershipServer(t, "gateway-ownership-token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	})
	assertClientDenied(t, label, doc, DocumentWriteProofRequest{
		TenantID: a2dTenant.String(), CompanyID: a2dCompany.String(), DocumentID: a2dDocument.String(),
		Operation: string(writeauthority.OpDocumentCancel),
	}, ErrDocumentResourceAuthorityUnavailable)
}

func TestDecodeOwnershipResponseStrict_Unit(t *testing.T) {
	good := ownershipPayloadJSON("document.cancel", false)
	if _, err := decodeOwnershipResponseStrict([]byte(good)); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeOwnershipResponseStrict([]byte(`{"tenant_id":"a","Tenant_ID":"b"}`)); !errors.Is(err, ErrDocumentResourceAuthorityUnavailable) {
		t.Fatalf("case variant: %v", err)
	}
}
