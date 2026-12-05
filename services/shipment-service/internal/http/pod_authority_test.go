package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	shipmenthttp "github.com/freight-platform/shipment-service/internal/http"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/google/uuid"
)

func TestC1GatewayProofAndCallerSpoof(t *testing.T) {
	facts := parentReady()
	store := &httpMem{parent: facts}
	svc := podauthority.NewService(store, nil)
	router := shipmenthttp.WithPODAuthority(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), "internal-token", svc)

	shipmentURL := "/internal/v1/shipments/" + facts.ShipmentID.String() + "/resource-authority?company_id=" + facts.ShipperCompanyID.String()
	req := httptest.NewRequest(http.MethodGet, shipmentURL, nil)
	req.Header.Set("X-Internal-Service-Name", "not-shipment-service")
	req.Header.Set("X-Company-ID", uuid.NewString())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("C1-015 missing token status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, shipmentURL, nil)
	req.Header.Set("X-Internal-Service-Token", "internal-token")
	req.Header.Set("X-Internal-Service-Name", "attacker")
	req.Header.Set("X-Tenant-ID", facts.TenantID.String())
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("C1-023 status = %d body = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["authority"] != "parent_shipment" || body["shipment_id"] != facts.ShipmentID.String() || body["tenant_id"] != facts.TenantID.String() {
		t.Fatalf("C1-023 body = %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "eyJ") || strings.Contains(rec.Body.String(), "PRIVATE") {
		t.Fatal("C1-021 proof response exposed a grant or key")
	}

	foreign := httptest.NewRequest(http.MethodGet, "/internal/v1/shipments/"+uuid.NewString()+"/resource-authority?company_id="+facts.ShipperCompanyID.String(), nil)
	foreign.Header.Set("X-Internal-Service-Token", "internal-token")
	foreign.Header.Set("X-Tenant-ID", facts.TenantID.String())
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, foreign)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("C1-002 status = %d", rec.Code)
	}
}

func TestC1LegacyPODRouteClosed(t *testing.T) {
	router := shipmenthttp.WithPODAuthority(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), "internal-token", podauthority.NewService(&httpMem{}, nil))
	for _, path := range []string{"/internal/v1/pod-uploads", "/internal/v1/pod-uploads/intent"} {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{}`))
		req.Header.Set("X-Internal-Service-Token", "internal-token")
		req.Header.Set("X-Internal-Service-Name", "shipment-service")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "legacy_pod_closed") {
			t.Fatalf("C1-022 %s status = %d body = %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestC1ProofRouteFailClosed(t *testing.T) {
	store := &httpMem{actionErr: podauthority.ErrUnavailable}
	router := shipmenthttp.WithPODAuthority(nil, "internal-token", podauthority.NewService(store, nil))
	payload := map[string]string{
		"operating_tenant_id": uuid.NewString(),
		"execution_id":        uuid.NewString(),
		"execution_action_id": uuid.NewString(),
	}
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/pod-authority/proofs", bytes.NewReader(raw))
	req.Header.Set("X-Internal-Service-Token", "internal-token")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || strings.Contains(rec.Body.String(), "eyJ") {
		t.Fatalf("C1-020 status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestC1RouterDoesNotMintOnExistingRoutes(t *testing.T) {
	base := shipmenthttp.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), pingDB{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "token", nil, "analytics-source-caller")
	router := shipmenthttp.WithPODAuthority(base, "token", nil)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound && strings.Contains(rec.Body.String(), "legacy_pod_closed") {
		t.Fatal("proof wrapper captured an unrelated route")
	}
}

type parentFacts = podauthority.ParentFacts

func parentReady() parentFacts {
	return podauthority.ParentFacts{
		ShipmentID:         uuid.New(),
		TenantID:           uuid.New(),
		Status:             "IN_TRANSIT",
		ShipperCompanyID:   uuid.New(),
		ConsigneeCompanyID: uuid.New(),
	}
}

type httpMem struct {
	parent    podauthority.ParentFacts
	actionErr error
}

func (m *httpMem) LoadAction(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (podauthority.ActionFacts, error) {
	if m.actionErr != nil {
		return podauthority.ActionFacts{}, m.actionErr
	}
	return podauthority.ActionFacts{}, podauthority.ErrUnavailable
}

func (m *httpMem) LoadParent(_ context.Context, tenantID, shipmentID uuid.UUID) (podauthority.ParentFacts, error) {
	if m.parent.ShipmentID != shipmentID || m.parent.TenantID != tenantID {
		return podauthority.ParentFacts{}, errDenied()
	}
	return m.parent, nil
}

func (m *httpMem) EvidencePresent(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	return false, podauthority.ErrUnavailable
}

func errDenied() error {
	return podauthority.ErrDenied
}
