package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/freight-platform/shipment-service/internal/domain"
)

const (
	analyticsSourcePath = "/internal/v1/analytics/operations-foundation"
	platformToken       = "shared-platform-token"
	callerToken         = "analytics-source-token"
)

type analyticsSourceStub struct {
	tenant uuid.UUID
	scope  domain.AnalyticsReadScope
	snap   domain.OperationsAnalyticsSourceSnapshot
}

func (s *analyticsSourceStub) OperationsFoundation(_ context.Context, tenantID uuid.UUID, scope domain.AnalyticsReadScope) (domain.OperationsAnalyticsSourceSnapshot, error) {
	s.tenant = tenantID
	s.scope = scope
	if s.snap.TenantID == uuid.Nil {
		s.snap.TenantID = tenantID
	}
	return s.snap, nil
}

func analyticsSourceRouter(stub *analyticsSourceStub) http.Handler {
	handler := NewOperationsAnalyticsSourceHandler(stub)
	auth := RequireAnalyticsSourceCaller(platformToken, callerToken)
	r := chi.NewRouter()
	r.With(auth).Get(analyticsSourcePath, handler.Get)
	r.With(auth).Get(OperationsFoundationV2Path, handler.GetExtended)
	return r
}

func TestOperationsAnalyticsSourceAuth(t *testing.T) {
	tenant := uuid.New()
	foreign := uuid.New()
	stub := &analyticsSourceStub{snap: domain.OperationsAnalyticsSourceSnapshot{ShipmentTotal: 2, OnTimeDeliveryDenominator: 1, OnTimeDeliveryNumerator: 1}}
	router := analyticsSourceRouter(stub)

	t.Run("missing token", func(t *testing.T) {
		rec := analyticsSourceCall(router, "", "", tenant.String(), "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("wrong token", func(t *testing.T) {
		rec := analyticsSourceCall(router, "other-token", AuthorizedAnalyticsCaller, tenant.String(), "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("shared platform token", func(t *testing.T) {
		rec := analyticsSourceCall(router, platformToken, AuthorizedAnalyticsCaller, tenant.String(), "")
		if rec.Code != http.StatusUnauthorized || stub.tenant != uuid.Nil {
			t.Fatalf("status %d tenant %s body %s", rec.Code, stub.tenant, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), platformToken) || strings.Contains(rec.Body.String(), callerToken) {
			t.Fatalf("response disclosed a credential: %s", rec.Body.String())
		}
	})
	t.Run("missing caller", func(t *testing.T) {
		rec := analyticsSourceCall(router, callerToken, "", tenant.String(), "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("wrong caller", func(t *testing.T) {
		rec := analyticsSourceCall(router, callerToken, "network-optimizer-service", tenant.String(), "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("missing tenant", func(t *testing.T) {
		rec := analyticsSourceCall(router, callerToken, AuthorizedAnalyticsCaller, "", "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("invalid tenant", func(t *testing.T) {
		rec := analyticsSourceCall(router, callerToken, AuthorizedAnalyticsCaller, "not-a-uuid", "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("authorized", func(t *testing.T) {
		rec := analyticsSourceCall(router, callerToken, AuthorizedAnalyticsCaller, tenant.String(), foreign.String())
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["tenantId"] != tenant.String() || body["tenantId"] == foreign.String() {
			t.Fatalf("%v", body)
		}
		if stub.tenant != tenant {
			t.Fatalf("reader tenant %s", stub.tenant)
		}
		for _, key := range []string{"sourceObservedAt", "OPS_SHIPMENTS_TOTAL", "OPS_ON_TIME_DELIVERY", "definitionVersion", "kpiId", "onTimePickupDenominator", "onTimePickupNumerator", "carriers", "latePickupCount", "lateDeliveryCount"} {
			if _, ok := body[key]; ok {
				t.Fatalf("unexpected %s", key)
			}
		}
		if _, ok := body["shipmentTotal"]; !ok {
			t.Fatalf("%v", body)
		}
	})
	t.Run("public route absent", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/analytics/operations-foundation", nil)
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status %d", rec.Code)
		}
	})
}

func TestOperationsAnalyticsSourceEmptyTenantIsOK(t *testing.T) {
	tenant := uuid.New()
	stub := &analyticsSourceStub{}
	router := analyticsSourceRouter(stub)
	rec := analyticsSourceCall(router, callerToken, AuthorizedAnalyticsCaller, tenant.String(), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var snap domain.OperationsAnalyticsSourceSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.TenantID != tenant || snap.ShipmentTotal != 0 || snap.OnTimeDeliveryDenominator != 0 || snap.OnTimeDeliveryNumerator != 0 || snap.ReturnCaseCount != 0 || snap.RedirectCaseCount != 0 {
		t.Fatalf("%+v", snap)
	}
}

func TestAnalyticsSourceCallerRejectsCollidingOrSharedSecret(t *testing.T) {
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler ran")
	})
	router := chi.NewRouter()
	router.With(RequireAnalyticsSourceCaller(platformToken, platformToken)).Get(analyticsSourcePath, handler)
	rec := analyticsSourceCall(router, platformToken, AuthorizedAnalyticsCaller, uuid.NewString(), "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), platformToken) {
		t.Fatalf("response disclosed a credential: %s", rec.Body.String())
	}
}

func TestOperationsAnalyticsSourceV1StaysCompatible(t *testing.T) {
	tenant := uuid.New()
	carrier := uuid.New()
	stub := &analyticsSourceStub{snap: domain.OperationsAnalyticsSourceSnapshot{
		ShipmentTotal: 3, OnTimePickupDenominator: 2, OnTimePickupNumerator: 1,
		OnTimeDeliveryDenominator: 2, OnTimeDeliveryNumerator: 1, ReturnCaseCount: 1, RedirectCaseCount: 0,
		Carriers: []domain.OperationsAnalyticsCarrierSource{{
			CarrierCompanyID: carrier, OnTimePickupDenominator: 2, OnTimePickupNumerator: 1,
			OnTimeDeliveryDenominator: 2, OnTimeDeliveryNumerator: 1,
		}},
	}}
	router := analyticsSourceRouter(stub)
	rec := analyticsSourceCall(router, callerToken, AuthorizedAnalyticsCaller, tenant.String(), uuid.NewString())
	decoder := json.NewDecoder(strings.NewReader(rec.Body.String()))
	decoder.DisallowUnknownFields()
	var payload struct {
		TenantID                  string `json:"tenantId"`
		ShipmentTotal             int64  `json:"shipmentTotal"`
		OnTimeDeliveryDenominator int64  `json:"onTimeDeliveryDenominator"`
		OnTimeDeliveryNumerator   int64  `json:"onTimeDeliveryNumerator"`
		ReturnCaseCount           int64  `json:"returnCaseCount"`
		RedirectCaseCount         int64  `json:"redirectCaseCount"`
	}
	if err := decoder.Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.TenantID != tenant.String() || payload.ShipmentTotal != 3 || payload.OnTimeDeliveryDenominator != 2 || payload.OnTimeDeliveryNumerator != 1 || payload.ReturnCaseCount != 1 {
		t.Fatalf("%+v", payload)
	}
}

func TestOperationsAnalyticsSourceV2AuthAndFacts(t *testing.T) {
	tenant := uuid.New()
	foreign := uuid.New()
	carrier := uuid.New()
	stub := &analyticsSourceStub{snap: domain.OperationsAnalyticsSourceSnapshot{
		ShipmentTotal: 2, OnTimePickupDenominator: 2, OnTimePickupNumerator: 1,
		OnTimeDeliveryDenominator: 1, OnTimeDeliveryNumerator: 1,
		Carriers: []domain.OperationsAnalyticsCarrierSource{{
			CarrierCompanyID: carrier, OnTimePickupDenominator: 2, OnTimePickupNumerator: 1,
			OnTimeDeliveryDenominator: 1, OnTimeDeliveryNumerator: 1,
		}},
	}}
	router := analyticsSourceRouter(stub)
	call := func(token, caller, headerTenant, queryTenant string) *httptest.ResponseRecorder {
		path := OperationsFoundationV2Path
		if queryTenant != "" {
			path += "?tenant_id=" + queryTenant
		}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("X-Internal-Service-Token", token)
		}
		if caller != "" {
			req.Header.Set("X-Internal-Service-Name", caller)
		}
		if headerTenant != "" {
			req.Header.Set("X-Tenant-ID", headerTenant)
		}
		req.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeTenant)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := call("", AuthorizedAnalyticsCaller, tenant.String(), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token %d", rec.Code)
	}
	if rec := call(callerToken, "network-optimizer-service", tenant.String(), ""); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong caller %d", rec.Code)
	}
	if rec := call(platformToken, AuthorizedAnalyticsCaller, tenant.String(), ""); rec.Code != http.StatusUnauthorized || stub.tenant != uuid.Nil {
		t.Fatalf("shared token status %d tenant %s", rec.Code, stub.tenant)
	}
	rec := call(callerToken, AuthorizedAnalyticsCaller, tenant.String(), foreign.String())
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	var snap domain.OperationsAnalyticsSourceSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.TenantID != tenant || stub.tenant != tenant || snap.OnTimePickupDenominator != 2 || snap.OnTimePickupNumerator != 1 || len(snap.Carriers) != 1 || snap.Carriers[0].CarrierCompanyID != carrier {
		t.Fatalf("%+v reader %s", snap, stub.tenant)
	}
	for _, key := range []string{"latePickupCount", "lateDeliveryCount", "sourceObservedAt"} {
		if strings.Contains(rec.Body.String(), key) {
			t.Fatalf("body %s", rec.Body.String())
		}
	}
}

func TestOperationsAnalyticsCompanyScopeIgnoresClientCompany(t *testing.T) {
	tenant := uuid.New()
	own := uuid.New()
	other := uuid.New()
	stub := &analyticsSourceStub{snap: domain.OperationsAnalyticsSourceSnapshot{
		ShipmentTotal: 1,
		Carriers: []domain.OperationsAnalyticsCarrierSource{{
			CarrierCompanyID: own, OnTimePickupDenominator: 1, OnTimePickupNumerator: 1,
		}},
	}}
	router := analyticsSourceRouter(stub)

	missing := httptest.NewRequest(http.MethodGet, OperationsFoundationV2Path, nil)
	missing.Header.Set("X-Internal-Service-Token", callerToken)
	missing.Header.Set("X-Internal-Service-Name", AuthorizedAnalyticsCaller)
	missing.Header.Set("X-Tenant-ID", tenant.String())
	missing.Header.Set("X-Company-ID", own.String())
	missingRec := httptest.NewRecorder()
	router.ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusForbidden || stub.tenant != uuid.Nil {
		t.Fatalf("client company status %d tenant %s", missingRec.Code, stub.tenant)
	}

	carrierReq := httptest.NewRequest(http.MethodGet, OperationsFoundationV2Path+"?carrier_company_id="+other.String(), nil)
	carrierReq.Header.Set("X-Internal-Service-Token", callerToken)
	carrierReq.Header.Set("X-Internal-Service-Name", AuthorizedAnalyticsCaller)
	carrierReq.Header.Set("X-Tenant-ID", tenant.String())
	carrierReq.Header.Set("X-Company-ID", other.String())
	carrierReq.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeCarrier)
	carrierReq.Header.Set("X-Analytics-Company-ID", own.String())
	carrierRec := httptest.NewRecorder()
	router.ServeHTTP(carrierRec, carrierReq)
	if carrierRec.Code != http.StatusForbidden || stub.tenant != uuid.Nil || strings.Contains(carrierRec.Body.String(), `"shipmentTotal"`) {
		t.Fatalf("carrier status %d tenant %s body %s", carrierRec.Code, stub.tenant, carrierRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, OperationsFoundationV2Path+"?carrier_company_id="+other.String(), nil)
	req.Header.Set("X-Internal-Service-Token", callerToken)
	req.Header.Set("X-Internal-Service-Name", AuthorizedAnalyticsCaller)
	req.Header.Set("X-Tenant-ID", tenant.String())
	req.Header.Set("X-Company-ID", other.String())
	req.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeShipper)
	req.Header.Set("X-Analytics-Company-ID", own.String())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body.String())
	}
	if stub.scope.Kind != domain.AnalyticsScopeShipper || stub.scope.CompanyID != own {
		t.Fatalf("scope %+v", stub.scope)
	}
	var snap domain.OperationsAnalyticsSourceSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.DispositionScope != domain.DispositionScopeUnavailable || snap.ReturnCaseCount != 0 || snap.RedirectCaseCount != 0 {
		t.Fatalf("%+v", snap)
	}
	if len(snap.Carriers) != 1 || snap.Carriers[0].CarrierCompanyID != own {
		t.Fatalf("%+v", snap.Carriers)
	}
	legacy := httptest.NewRequest(http.MethodGet, analyticsSourcePath, nil)
	legacy.Header.Set("X-Internal-Service-Token", callerToken)
	legacy.Header.Set("X-Internal-Service-Name", AuthorizedAnalyticsCaller)
	legacy.Header.Set("X-Tenant-ID", tenant.String())
	legacy.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeCarrier)
	legacy.Header.Set("X-Analytics-Company-ID", own.String())
	legacyRec := httptest.NewRecorder()
	router.ServeHTTP(legacyRec, legacy)
	if legacyRec.Code != http.StatusForbidden || strings.Contains(legacyRec.Body.String(), `"shipmentTotal"`) {
		t.Fatalf("legacy company status %d %s", legacyRec.Code, legacyRec.Body.String())
	}
}

func analyticsSourceCall(router http.Handler, token, caller, tenant, queryTenant string) *httptest.ResponseRecorder {
	path := analyticsSourcePath
	if queryTenant != "" {
		path += "?tenant_id=" + queryTenant
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("X-Internal-Service-Token", token)
	}
	if caller != "" {
		req.Header.Set("X-Internal-Service-Name", caller)
	}
	if tenant != "" {
		req.Header.Set("X-Tenant-ID", tenant)
	}
	req.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeTenant)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
