package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/document-service/internal/service"
	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

func TestOwnershipRouteA2B(t *testing.T) {
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	token := "gateway-ownership-token"
	docs := &routeDocs{doc: &domain.Document{
		ID: documentID, TenantID: tenant, OwnerCompanyID: company,
		DocumentStatus: domain.DocumentStatusDraft, Version: 2,
	}}
	svc := service.NewDocumentService(docs)
	handler := NewOwnershipHandler(svc, token)
	router := chi.NewRouter()
	router.Get("/internal/v1/documents/{documentId}/write-authority", handler.Get)
	path := ownershipPath(documentID, company, string(writeauthority.OpDocumentFileUpload))
	auth := map[string]string{
		"X-Tenant-ID":              tenant.String(),
		"X-Internal-Service-Token": token,
		"X-Internal-Service-Name":  ownershipGatewayCaller,
	}

	t.Run("A2B-004", func(t *testing.T) {
		rec := serveOwnership(router, path, map[string]string{
			"X-Tenant-ID":             tenant.String(),
			"X-Internal-Service-Name": ownershipGatewayCaller,
		})
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), ownershipUnauthMessage) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("A2B-005", func(t *testing.T) {
		nameOnly := serveOwnership(router, path, map[string]string{
			"X-Tenant-ID":             tenant.String(),
			"X-Internal-Service-Name": ownershipGatewayCaller,
		})
		spoof := serveOwnership(router, path, map[string]string{
			"X-Tenant-ID":              tenant.String(),
			"X-Internal-Service-Token": token,
			"X-Internal-Service-Name":  "shipment-service",
		})
		if nameOnly.Code != http.StatusUnauthorized || spoof.Code != http.StatusUnauthorized || nameOnly.Body.String() != spoof.Body.String() {
			t.Fatalf("name=%d %s spoof=%d %s", nameOnly.Code, nameOnly.Body.String(), spoof.Code, spoof.Body.String())
		}
	})

	t.Run("A2B-001", func(t *testing.T) {
		header := map[string]string{}
		for key, value := range auth {
			header[key] = value
		}
		header["X-Company-ID"] = uuid.NewString()
		rec := serveOwnership(router, path, header)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"authority":"document_owner"`) || strings.Contains(rec.Body.String(), "document_number") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	missing := serveOwnership(router, ownershipPath(uuid.New(), company, string(writeauthority.OpDocumentFileUpload)), auth)
	foreign := serveOwnership(router, ownershipPath(documentID, uuid.New(), string(writeauthority.OpDocumentFileUpload)), auth)
	admin := map[string]string{}
	for key, value := range auth {
		admin[key] = value
	}
	admin["X-Role"] = "PLATFORM_ADMIN"
	adminDenied := serveOwnership(router, ownershipPath(documentID, uuid.New(), string(writeauthority.OpDocumentFileUpload)), admin)
	if missing.Code != http.StatusForbidden || foreign.Body.String() != missing.Body.String() || adminDenied.Body.String() != missing.Body.String() {
		t.Fatalf("oracle missing=%s foreign=%s admin=%s", missing.Body.String(), foreign.Body.String(), adminDenied.Body.String())
	}
}

func TestOwnershipAuthenticationR1(t *testing.T) {
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	path := ownershipPath(documentID, company, string(writeauthority.OpDocumentFileUpload))
	docs := &routeDocs{doc: &domain.Document{
		ID: documentID, TenantID: tenant, OwnerCompanyID: company,
		DocumentStatus: domain.DocumentStatusDraft, Version: 2,
	}}
	svc := service.NewDocumentService(docs)

	t.Run("R1-010", func(t *testing.T) {
		router := ownershipRouter(NewOwnershipHandler(svc, "ownership-token"))
		rec := serveOwnership(router, path, map[string]string{
			"X-Tenant-ID":              tenant.String(),
			"X-Internal-Service-Token": "pod-token",
			"X-Internal-Service-Name":  ownershipGatewayCaller,
		})
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), ownershipUnauthMessage) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("R1-011", func(t *testing.T) {
		t.Setenv(ownershipTokenEnv, "")
		router := ownershipRouter(NewOwnershipHandlerFromEnv(svc))
		rec := serveOwnership(router, path, map[string]string{
			"X-Tenant-ID":              tenant.String(),
			"X-Internal-Service-Token": "ownership-token",
			"X-Internal-Service-Name":  ownershipGatewayCaller,
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("R1-012", func(t *testing.T) {
		const shared = "shared-internal-test-token"
		t.Setenv(ownershipTokenEnv, shared)
		t.Setenv("POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN", shared)
		ownership := ownershipRouter(NewOwnershipHandlerFromEnv(svc))
		pod := chi.NewRouter()
		pod.Use(internalauth.Config{Token: os.Getenv("POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN")}.Middleware)
		pod.Use(RequireShipmentServiceCaller)
		pod.Get("/internal/v1/pod-action-evidence", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		wrongName := serveOwnership(ownership, path, map[string]string{
			"X-Tenant-ID":              tenant.String(),
			"X-Internal-Service-Token": shared,
			"X-Internal-Service-Name":  "shipment-service",
		})
		accepted := serveOwnership(ownership, path, map[string]string{
			"X-Tenant-ID":              tenant.String(),
			"X-Internal-Service-Token": shared,
			"X-Internal-Service-Name":  ownershipGatewayCaller,
		})
		podAsGateway := serveOwnership(pod, "/internal/v1/pod-action-evidence", map[string]string{
			"X-Internal-Service-Token": shared,
			"X-Internal-Service-Name":  ownershipGatewayCaller,
		})
		podAsShipment := serveOwnership(pod, "/internal/v1/pod-action-evidence", map[string]string{
			"X-Internal-Service-Token": shared,
			"X-Internal-Service-Name":  "shipment-service",
		})
		if wrongName.Code != http.StatusUnauthorized || accepted.Code != http.StatusOK || podAsGateway.Code != http.StatusForbidden || podAsShipment.Code != http.StatusNoContent {
			t.Fatalf("ownership-spoof=%d ownership-ok=%d pod-gateway=%d pod-shipment=%d", wrongName.Code, accepted.Code, podAsGateway.Code, podAsShipment.Code)
		}
	})
}

func TestOwnershipAuthenticationR2(t *testing.T) {
	const ownershipToken = "ownership-gateway-token-r2"
	const podToken = "pod-shipment-token-r2"
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	path := ownershipPath(documentID, company, string(writeauthority.OpDocumentFileUpload))
	docs := &routeDocs{doc: &domain.Document{
		ID: documentID, TenantID: tenant, OwnerCompanyID: company,
		DocumentStatus: domain.DocumentStatusDraft, Version: 2,
	}}
	svc := service.NewDocumentService(docs)
	t.Setenv(ownershipTokenEnv, ownershipToken)
	t.Setenv("POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN", podToken)
	ownership := ownershipRouter(NewOwnershipHandlerFromEnv(svc))
	pod := chi.NewRouter()
	pod.Use(internalauth.Config{Token: podToken}.Middleware)
	pod.Use(RequireShipmentServiceCaller)
	pod.Get("/internal/v1/pod-action-evidence", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	valid := serveOwnership(ownership, path, map[string]string{
		"X-Tenant-ID": tenant.String(), "X-Internal-Service-Token": ownershipToken, "X-Internal-Service-Name": ownershipGatewayCaller,
	})
	wrong := serveOwnership(ownership, path, map[string]string{
		"X-Tenant-ID": tenant.String(), "X-Internal-Service-Token": "not-a-configured-token", "X-Internal-Service-Name": ownershipGatewayCaller,
	})
	cross := serveOwnership(ownership, path, map[string]string{
		"X-Tenant-ID": tenant.String(), "X-Internal-Service-Token": podToken, "X-Internal-Service-Name": ownershipGatewayCaller,
	})
	missing := serveOwnership(ownership, path, map[string]string{
		"X-Tenant-ID": tenant.String(), "X-Internal-Service-Name": ownershipGatewayCaller,
	})
	podWithOwnership := serveOwnership(pod, "/internal/v1/pod-action-evidence", map[string]string{
		"X-Internal-Service-Token": ownershipToken, "X-Internal-Service-Name": "shipment-service",
	})
	podValid := serveOwnership(pod, "/internal/v1/pod-action-evidence", map[string]string{
		"X-Internal-Service-Token": podToken, "X-Internal-Service-Name": "shipment-service",
	})
	if valid.Code != http.StatusOK || wrong.Code != http.StatusUnauthorized || cross.Code != http.StatusUnauthorized || missing.Code != http.StatusUnauthorized || podWithOwnership.Code != http.StatusUnauthorized || podValid.Code != http.StatusNoContent {
		t.Fatalf("valid=%d wrong=%d cross=%d missing=%d pod-cross=%d pod-valid=%d", valid.Code, wrong.Code, cross.Code, missing.Code, podWithOwnership.Code, podValid.Code)
	}
	for _, rec := range []*httptest.ResponseRecorder{valid, wrong, cross, missing, podWithOwnership, podValid} {
		body := rec.Body.String()
		if strings.Contains(body, ownershipToken) || strings.Contains(body, podToken) {
			t.Fatal("response included a credential")
		}
	}
}

func TestWhitespaceInternalTokenDoesNotAuthorizeR3(t *testing.T) {
	tenant := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	company := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	documentID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	path := ownershipPath(documentID, company, string(writeauthority.OpDocumentFileUpload))
	svc := service.NewDocumentService(&routeDocs{doc: &domain.Document{
		ID: documentID, TenantID: tenant, OwnerCompanyID: company,
		DocumentStatus: domain.DocumentStatusDraft, Version: 2,
	}})
	t.Setenv(ownershipTokenEnv, " \t ")
	t.Setenv("POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN", " \t ")
	ownership := ownershipRouter(NewOwnershipHandlerFromEnv(svc))
	pod := chi.NewRouter()
	pod.Use(internalauth.Config{Token: " \t "}.Middleware)
	pod.Use(RequireShipmentServiceCaller)
	pod.Get("/internal/v1/pod-action-evidence", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	ownershipRec := serveOwnership(ownership, path, map[string]string{
		"X-Tenant-ID": tenant.String(), "X-Internal-Service-Token": " \t ", "X-Internal-Service-Name": ownershipGatewayCaller,
	})
	podRec := serveOwnership(pod, "/internal/v1/pod-action-evidence", map[string]string{
		"X-Internal-Service-Token": " \t ", "X-Internal-Service-Name": "shipment-service",
	})
	if ownershipRec.Code != http.StatusUnauthorized || podRec.Code != http.StatusUnauthorized {
		t.Fatalf("ownership=%d pod=%d", ownershipRec.Code, podRec.Code)
	}
}

func ownershipRouter(handler *OwnershipHandler) http.Handler {
	router := chi.NewRouter()
	router.Get("/internal/v1/documents/{documentId}/write-authority", handler.Get)
	return router
}

func ownershipPath(documentID, companyID uuid.UUID, operation string) string {
	return "/internal/v1/documents/" + documentID.String() + "/write-authority?company_id=" + companyID.String() + "&operation=" + operation
}

func serveOwnership(router http.Handler, path string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for key, value := range header {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

type routeDocs struct {
	doc *domain.Document
}

func (s *routeDocs) CompanyExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, errors.New("write")
}
func (s *routeDocs) ShipmentExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, errors.New("write")
}
func (s *routeDocs) CreateDocument(context.Context, domain.CreateDocumentInput) (*domain.Document, *domain.DocumentVersion, error) {
	return nil, nil, errors.New("write")
}
func (s *routeDocs) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.DocumentDetail, error) {
	return nil, errors.New("write")
}
func (s *routeDocs) List(context.Context, domain.ListDocumentsFilter) ([]domain.Document, int, error) {
	return nil, 0, errors.New("write")
}
func (s *routeDocs) GetByIDAndTenant(_ context.Context, id, tenantID uuid.UUID) (*domain.Document, error) {
	if s.doc == nil || s.doc.ID != id || s.doc.TenantID != tenantID {
		return nil, apperrors.NotFound("document not found")
	}
	return s.doc, nil
}
func (s *routeDocs) HasVersions(context.Context, uuid.UUID) (bool, error) { return true, nil }
func (s *routeDocs) CreateVersion(context.Context, uuid.UUID, domain.CreateDocumentVersionInput) (*domain.DocumentVersion, error) {
	return nil, errors.New("write")
}
func (s *routeDocs) VersionBelongsToDocument(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}
func (s *routeDocs) AddFile(context.Context, uuid.UUID, domain.CreateDocumentFileInput) (*domain.DocumentFile, error) {
	return nil, errors.New("write")
}
func (s *routeDocs) UpdateDocumentStatus(context.Context, uuid.UUID, uuid.UUID, string, int) (*domain.Document, error) {
	return nil, errors.New("write")
}
