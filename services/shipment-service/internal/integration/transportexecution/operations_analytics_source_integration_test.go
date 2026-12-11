//go:build integration

package transportexecution

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/shipment-service/internal/domain"
	shipmenthttp "github.com/freight-platform/shipment-service/internal/http"
	"github.com/freight-platform/shipment-service/internal/repository"
)

func TestOperationsAnalyticsSourceDatabaseMode(t *testing.T) {
	const valid = "postgres://rfx_test:rfx_test@127.0.0.1:5432/freight_test?sslmode=disable"
	t.Run("local embedded only when unconfigured", func(t *testing.T) {
		t.Setenv("REQUIRE_TEST_DATABASE", "")
		t.Setenv("TEST_DATABASE_URL", "")
		t.Setenv("CI", "")
		external, err := analyticsDatabasePlan()
		if err != nil || external {
			t.Fatalf("external=%v err=%v", external, err)
		}
	})
	t.Run("missing url", func(t *testing.T) {
		t.Setenv("REQUIRE_TEST_DATABASE", "1")
		t.Setenv("TEST_DATABASE_URL", "")
		t.Setenv("CI", "")
		if _, err := analyticsDatabasePlan(); err == nil {
			t.Fatal("missing TEST_DATABASE_URL was accepted")
		}
	})
	t.Run("invalid requirement", func(t *testing.T) {
		t.Setenv("REQUIRE_TEST_DATABASE", "maybe")
		t.Setenv("TEST_DATABASE_URL", valid)
		t.Setenv("CI", "")
		if _, err := analyticsDatabasePlan(); err == nil {
			t.Fatal("invalid REQUIRE_TEST_DATABASE was accepted")
		}
	})
	t.Run("invalid url", func(t *testing.T) {
		t.Setenv("REQUIRE_TEST_DATABASE", "1")
		t.Setenv("TEST_DATABASE_URL", "not-a-database-url")
		t.Setenv("CI", "true")
		if _, err := analyticsDatabasePlan(); err == nil {
			t.Fatal("invalid TEST_DATABASE_URL was accepted")
		}
	})
	t.Run("required external does not select embedded", func(t *testing.T) {
		t.Setenv("REQUIRE_TEST_DATABASE", "1")
		t.Setenv("TEST_DATABASE_URL", valid)
		t.Setenv("CI", "")
		external, err := analyticsDatabasePlan()
		if err != nil || !external {
			t.Fatalf("external=%v err=%v", external, err)
		}
	})
	t.Run("ci without url", func(t *testing.T) {
		t.Setenv("REQUIRE_TEST_DATABASE", "")
		t.Setenv("TEST_DATABASE_URL", "")
		t.Setenv("CI", "true")
		if _, err := analyticsDatabasePlan(); err == nil {
			t.Fatal("CI without TEST_DATABASE_URL was accepted")
		}
	})
}

func analyticsDatabasePlan() (bool, error) {
	raw := strings.TrimSpace(os.Getenv("REQUIRE_TEST_DATABASE"))
	required := false
	if raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			required = true
		case "0", "false", "no", "off":
		default:
			return false, errors.New("invalid REQUIRE_TEST_DATABASE")
		}
	}
	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	ci := strings.EqualFold(strings.TrimSpace(os.Getenv("CI")), "true")
	if required || ci || adminURL != "" {
		if adminURL == "" {
			return false, errors.New("TEST_DATABASE_URL is required")
		}
		if _, err := pgxpool.ParseConfig(adminURL); err != nil {
			return false, errors.New("TEST_DATABASE_URL is invalid")
		}
		return true, nil
	}
	return false, nil
}

func startAnalyticsPostgres(t *testing.T) *execEnv {
	t.Helper()
	useExternal, err := analyticsDatabasePlan()
	if err != nil {
		t.Fatal(err)
	}
	if useExternal {
		t.Setenv("CI", "true")
	}
	return startPostgres(t)
}

func TestOperationsAnalyticsSourceContract(t *testing.T) {
	env := startAnalyticsPostgres(t)
	if err := execSQLFile(env.ctx, env.pool, filepath.Join(env.migrations, "000093_tms_delivery_disposition_v0_1.up.sql")); err != nil {
		t.Fatal(err)
	}
	equalAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	earlyAt := equalAt.Add(-2 * time.Hour)
	lateAt := equalAt.Add(3 * time.Hour)

	tenantA := seedTenant(t, env, "analytics-a")
	graphA := seedAnalyticsGraph(t, env, tenantA)
	current := insertAnalyticsShipment(t, env, tenantA, graphA, "CREATED", nil, nil, false)
	insertAnalyticsShipment(t, env, tenantA, graphA, "DELIVERED", &equalAt, &equalAt, true)
	insertAnalyticsShipment(t, env, tenantA, graphA, "DELIVERED", &equalAt, &equalAt, false)
	insertAnalyticsShipment(t, env, tenantA, graphA, "DELIVERED", &equalAt, &earlyAt, false)
	insertAnalyticsShipment(t, env, tenantA, graphA, "DELIVERED", &equalAt, &lateAt, false)
	insertAnalyticsShipment(t, env, tenantA, graphA, "CREATED", &equalAt, nil, false)
	insertAnalyticsShipment(t, env, tenantA, graphA, "CREATED", nil, &equalAt, false)
	execA := projectAnalyticsExecution(t, env, tenantA, graphA, current)
	insertAnalyticsCase(t, env, tenantA, execA, domain.DispositionReturnToOrigin)
	insertAnalyticsCase(t, env, tenantA, execA, domain.DispositionReturnToOrigin)
	insertAnalyticsCase(t, env, tenantA, execA, domain.DispositionRedirect)
	insertAnalyticsCase(t, env, tenantA, execA, domain.DispositionHold)
	insertAnalyticsCase(t, env, tenantA, execA, "")

	tenantB := seedTenant(t, env, "analytics-b")
	graphB := seedAnalyticsGraph(t, env, tenantB)
	currentB := insertAnalyticsShipment(t, env, tenantB, graphB, "DELIVERED", &equalAt, &equalAt, false)
	insertAnalyticsShipment(t, env, tenantB, graphB, "CREATED", nil, nil, false)
	execB := projectAnalyticsExecution(t, env, tenantB, graphB, currentB)
	insertAnalyticsCase(t, env, tenantB, execB, domain.DispositionReturnToOrigin)
	insertAnalyticsCase(t, env, tenantB, execB, domain.DispositionRedirect)

	router := shipmenthttp.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), env.pool, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "analytics-token", nil, "analytics-source-caller")
	assertAnalyticsCallerRejected(t, router, tenantA)
	before := readAnalyticsSource(t, router, tenantA)
	wantA := domain.OperationsAnalyticsSourceSnapshot{
		TenantID: tenantA, ShipmentTotal: 6, OnTimeDeliveryDenominator: 3, OnTimeDeliveryNumerator: 2, ReturnCaseCount: 2, RedirectCaseCount: 1,
	}
	assertAnalyticsV1(t, before, wantA)
	assertAnalyticsV1(t, readAnalyticsSource(t, router, tenantA), wantA)
	wantB := domain.OperationsAnalyticsSourceSnapshot{
		TenantID: tenantB, ShipmentTotal: 2, OnTimeDeliveryDenominator: 1, OnTimeDeliveryNumerator: 1, ReturnCaseCount: 1, RedirectCaseCount: 1,
	}
	assertAnalyticsV1(t, readAnalyticsSource(t, router, tenantB), wantB)
	ownShipper := readAnalyticsSourceScoped(t, router, tenantA, domain.AnalyticsScopeShipper, graphA.shipper)
	if ownShipper.TenantID != tenantA || ownShipper.ShipmentTotal != 6 || ownShipper.OnTimePickupDenominator != 0 || ownShipper.OnTimePickupNumerator != 0 || ownShipper.OnTimeDeliveryDenominator != 3 || ownShipper.OnTimeDeliveryNumerator != 2 || ownShipper.ReturnCaseCount != 0 || ownShipper.RedirectCaseCount != 0 || ownShipper.DispositionScope != domain.DispositionScopeUnavailable {
		t.Fatalf("AN-SEC-002 %+v", ownShipper)
	}
	ownTenantB := readAnalyticsSourceScoped(t, router, tenantB, domain.AnalyticsScopeShipper, graphB.shipper)
	if ownTenantB.ShipmentTotal != 2 || ownTenantB.ReturnCaseCount != 0 || ownTenantB.RedirectCaseCount != 0 || ownTenantB.DispositionScope != domain.DispositionScopeUnavailable {
		t.Fatalf("AN-SEC-002 tenant B %+v", ownTenantB)
	}
	foreignShipperOnTenantB := readAnalyticsSourceScoped(t, router, tenantB, domain.AnalyticsScopeShipper, graphA.shipper)
	if foreignShipperOnTenantB.ShipmentTotal != 0 || foreignShipperOnTenantB.ReturnCaseCount != 0 || foreignShipperOnTenantB.RedirectCaseCount != 0 || len(foreignShipperOnTenantB.Carriers) != 0 {
		t.Fatalf("AN-SEC-005 %+v", foreignShipperOnTenantB)
	}
	emptyID := uuid.New()
	assertAnalyticsV1(t, readAnalyticsSource(t, router, emptyID), domain.OperationsAnalyticsSourceSnapshot{TenantID: emptyID})
	assertAnalyticsIndexPlan(t, env, tenantA)
}

func assertAnalyticsV1(t *testing.T, got, want domain.OperationsAnalyticsSourceSnapshot) {
	t.Helper()
	if got.TenantID != want.TenantID || got.ShipmentTotal != want.ShipmentTotal || got.OnTimeDeliveryDenominator != want.OnTimeDeliveryDenominator || got.OnTimeDeliveryNumerator != want.OnTimeDeliveryNumerator || got.ReturnCaseCount != want.ReturnCaseCount || got.RedirectCaseCount != want.RedirectCaseCount {
		t.Fatalf("%+v", got)
	}
	if got.OnTimePickupDenominator != 0 || got.OnTimePickupNumerator != 0 || got.Carriers != nil {
		t.Fatalf("v1 leaked extended fields %+v", got)
	}
}

func assertAnalyticsCallerRejected(t *testing.T, router http.Handler, tenantID uuid.UUID) {
	t.Helper()
	call := func(token, caller string) int {
		req := httptest.NewRequest(http.MethodGet, "/internal/v1/analytics/operations-foundation-v2?tenant_id="+uuid.NewString(), nil)
		req.Header.Set("X-Internal-Service-Token", token)
		req.Header.Set("X-Internal-Service-Name", caller)
		req.Header.Set("X-Tenant-ID", tenantID.String())
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if token != "" && strings.Contains(rec.Body.String(), token) {
			t.Fatalf("response disclosed a credential")
		}
		return rec.Code
	}
	if code := call("analytics-token", "analytics-service"); code != http.StatusUnauthorized {
		t.Fatalf("shared token status %d", code)
	}
	if code := call("analytics-source-caller", "api-gateway"); code != http.StatusForbidden {
		t.Fatalf("wrong caller status %d", code)
	}
	if code := call("", "analytics-service"); code != http.StatusUnauthorized {
		t.Fatalf("empty token status %d", code)
	}
}

func readAnalyticsSource(t *testing.T, router http.Handler, tenantID uuid.UUID) domain.OperationsAnalyticsSourceSnapshot {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/internal/v1/analytics/operations-foundation?tenant_id="+uuid.NewString(), nil)
	req.Header.Set("X-Internal-Service-Token", "analytics-source-caller")
	req.Header.Set("X-Internal-Service-Name", "analytics-service")
	req.Header.Set("X-Tenant-ID", tenantID.String())
	req.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeTenant)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "sourceObservedAt") || strings.Contains(rec.Body.String(), "OPS_") {
		t.Fatalf("body %s", rec.Body.String())
	}
	var snap domain.OperationsAnalyticsSourceSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	return snap
}

type analyticsGraph struct {
	shipper   uuid.UUID
	consignee uuid.UUID
	carrier   uuid.UUID
	origin    uuid.UUID
	dest      uuid.UUID
	cargo     uuid.UUID
}

func seedAnalyticsGraph(t *testing.T, env *execEnv, tenantID uuid.UUID) analyticsGraph {
	t.Helper()
	graph := analyticsGraph{
		shipper:   seedCompany(t, env, tenantID, "SHIPPER", "Analytics shipper"),
		consignee: seedCompany(t, env, tenantID, "CONSIGNEE", "Analytics consignee"),
		carrier:   seedCompany(t, env, tenantID, "CARRIER", "Analytics carrier"),
		origin:    uuid.New(),
		dest:      uuid.New(),
		cargo:     uuid.New(),
	}
	for _, row := range []struct {
		id   uuid.UUID
		name string
	}{{graph.origin, "Analytics origin"}, {graph.dest, "Analytics destination"}} {
		if _, err := env.pool.Exec(env.ctx, `INSERT INTO transport.locations (id, tenant_id, location_type, name, country_code) VALUES ($1,$2,'WAREHOUSE',$3,'RU')`, row.id, tenantID, row.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := env.pool.Exec(env.ctx, `INSERT INTO transport.cargoes (id, tenant_id, cargo_type, description) VALUES ($1,$2,'GENERAL','Analytics cargo')`, graph.cargo, tenantID); err != nil {
		t.Fatal(err)
	}
	return graph
}

func insertAnalyticsShipment(t *testing.T, env *execEnv, tenantID uuid.UUID, graph analyticsGraph, status string, planned, actual *time.Time, deleted bool) seededShipment {
	t.Helper()
	orderID := uuid.New()
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO transport.transport_orders (
			id, tenant_id, order_number, status, shipper_company_id, consignee_company_id,
			origin_location_id, destination_location_id, transport_mode
		) VALUES ($1,$2,$3,'ASSIGNED',$4,$5,$6,$7,'ROAD')
	`, orderID, tenantID, "TO-"+orderID.String()[:8], graph.shipper, graph.consignee, graph.origin, graph.dest); err != nil {
		t.Fatal(err)
	}
	shipmentID := uuid.New()
	var deletedAt *time.Time
	if deleted {
		at := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
		deletedAt = &at
	}
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO transport.shipments (
			id, tenant_id, shipment_number, transport_order_id, shipper_company_id, consignee_company_id,
			origin_location_id, destination_location_id, cargo_id, transport_mode, status,
			planned_delivery_at, actual_delivery_at, deleted_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'ROAD',$10,$11,$12,$13,1)
	`, shipmentID, tenantID, "SHP-"+shipmentID.String()[:8], orderID, graph.shipper, graph.consignee, graph.origin, graph.dest, graph.cargo, status, planned, actual, deletedAt); err != nil {
		t.Fatal(err)
	}
	return seededShipment{
		tenantID: tenantID, shipperID: graph.shipper, consigneeID: graph.consignee,
		originID: graph.origin, cargoID: graph.cargo, shipmentID: shipmentID, subjectID: uuid.New(),
	}
}

type analyticsExecution struct {
	execution uuid.UUID
	revision  uuid.UUID
	stop      uuid.UUID
	action    uuid.UUID
	shipment  seededShipment
}

func projectAnalyticsExecution(t *testing.T, env *execEnv, tenantID uuid.UUID, graph analyticsGraph, shipment seededShipment) analyticsExecution {
	t.Helper()
	version := 1
	stopID := uuid.New()
	duration := 600
	end := uuid.New()
	cmd := domain.ProjectionCommand{
		ActivationID: uuid.New(), ActivationVersion: 2, ActivationStatus: domain.ActivationStatusPendingExecution,
		RoutePlanID: uuid.New(), RoutePlanVersion: 4, PlanningMode: domain.PlanningModeCurrentTrip,
		OperatingTenantID: tenantID, ContextShipmentID: &shipment.shipmentID, ContextShipmentTenantID: &shipment.tenantID,
		ContextShipmentVersion: &version, CarrierCompanyID: graph.carrier, EvaluationFingerprint: "analytics-source",
		ExecutionSubjects: []domain.ProjectionSubject{materialSubject(shipment, version)},
		Stops: []domain.ProjectionStop{
			{RoutePlanStopID: uuid.New(), Ordinal: 0, StopRole: domain.StopRoleStart, PointKind: domain.PointKindPositionAnchor, Latitude: 55.7, Longitude: 37.6},
			{RoutePlanStopID: stopID, Ordinal: 1, StopRole: domain.StopRoleCargo, PointKind: domain.PointKindCanonicalLocation, LocationID: &graph.origin, Latitude: 55.8, Longitude: 37.7, ServiceDurationSeconds: &duration},
			{RoutePlanStopID: end, Ordinal: 2, StopRole: domain.StopRoleEnd, PointKind: domain.PointKindCanonicalLocation, LocationID: &graph.dest, Latitude: 56, Longitude: 38},
		},
		Actions: []domain.ProjectionAction{materialAction(stopID, shipment, version, 0)},
	}
	result, err := env.svc.CreateExecutionProjectionFromActivation(env.ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	var stop uuid.UUID
	if err := env.pool.QueryRow(env.ctx, `SELECT id FROM transport.transport_execution_stops WHERE execution_id=$1 AND ordinal=1`, result.ExecutionID).Scan(&stop); err != nil {
		t.Fatal(err)
	}
	var action uuid.UUID
	if err := env.pool.QueryRow(env.ctx, `SELECT id FROM transport.transport_execution_actions WHERE execution_stop_id=$1`, stop).Scan(&action); err != nil {
		t.Fatal(err)
	}
	return analyticsExecution{execution: result.ExecutionID, revision: result.RevisionID, stop: stop, action: action, shipment: shipment}
}

func insertAnalyticsCase(t *testing.T, env *execEnv, tenantID uuid.UUID, exec analyticsExecution, dispositionType string) {
	t.Helper()
	var kind *string
	if dispositionType != "" {
		kind = &dispositionType
	}
	now := time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC)
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO transport.delivery_disposition_cases (
			id, operating_tenant_id, execution_id, source_revision_id, source_execution_stop_id, source_action_id,
			shipment_id, shipment_tenant_id, cargo_id,
			attempted_quantity, accepted_quantity, rejected_quantity,
			pending_quantity, return_reserved_quantity, redirect_reserved_quantity, hold_reserved_quantity, resolved_quantity,
			uom, reason_code, disposition_type, status,
			created_by_actor_kind, created_at, updated_at, version
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,
			1,0,1,1,0,0,0,0,
			'PALLET','DAMAGE',$10,'OPEN',
			'DRIVER',$11,$11,1
		)
	`, uuid.New(), tenantID, exec.execution, exec.revision, exec.stop, exec.action, exec.shipment.shipmentID, exec.shipment.tenantID, exec.shipment.cargoID, kind, now); err != nil {
		t.Fatal(err)
	}
}

func TestOperationsAnalyticsSourcePickupAndCarriers(t *testing.T) {
	env := startAnalyticsPostgres(t)
	if err := execSQLFile(env.ctx, env.pool, filepath.Join(env.migrations, "000093_tms_delivery_disposition_v0_1.up.sql")); err != nil {
		t.Fatal(err)
	}
	equalAt := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	earlyAt := equalAt.Add(-2 * time.Hour)
	lateAt := equalAt.Add(3 * time.Hour)

	tenantA := seedTenant(t, env, "pickup-a")
	graphA := seedAnalyticsGraph(t, env, tenantA)
	carrierB := seedCompany(t, env, tenantA, "CARRIER", "Analytics carrier B")
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, &graphA.carrier, &equalAt, &equalAt, &equalAt, &equalAt, false)
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, &graphA.carrier, &equalAt, &earlyAt, &equalAt, &lateAt, false)
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, &carrierB, &equalAt, &lateAt, &equalAt, nil, false)
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, &carrierB, nil, &equalAt, &equalAt, &equalAt, false)
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, &graphA.carrier, &equalAt, nil, nil, nil, false)
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, &graphA.carrier, &equalAt, &equalAt, &equalAt, &equalAt, true)
	insertAnalyticsOperationalShipment(t, env, tenantA, graphA, nil, &equalAt, &equalAt, &equalAt, &equalAt, false)

	tenantB := seedTenant(t, env, "pickup-b")
	graphB := seedAnalyticsGraph(t, env, tenantB)
	insertAnalyticsOperationalShipment(t, env, tenantB, graphB, &graphB.carrier, &equalAt, &equalAt, &equalAt, &equalAt, false)

	router := shipmenthttp.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), env.pool, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "analytics-token", nil, "analytics-source-caller")
	got := readAnalyticsSourceV2(t, router, tenantA, tenantB)
	if got.TenantID != tenantA || got.ShipmentTotal != 6 || got.OnTimePickupDenominator != 4 || got.OnTimePickupNumerator != 3 || got.OnTimeDeliveryDenominator != 4 || got.OnTimeDeliveryNumerator != 3 || got.ReturnCaseCount != 0 || got.RedirectCaseCount != 0 {
		t.Fatalf("SRC03B tenant %+v", got)
	}
	if len(got.Carriers) != 2 {
		t.Fatalf("SRC03B_09 %+v", got.Carriers)
	}
	byCarrier := map[uuid.UUID]domain.OperationsAnalyticsCarrierSource{}
	for _, row := range got.Carriers {
		if _, ok := byCarrier[row.CarrierCompanyID]; ok {
			t.Fatalf("duplicate %s", row.CarrierCompanyID)
		}
		byCarrier[row.CarrierCompanyID] = row
	}
	if _, ok := byCarrier[uuid.Nil]; ok {
		t.Fatal("SRC03B_08 nil carrier row")
	}
	if _, ok := byCarrier[graphB.carrier]; ok {
		t.Fatal("SRC03B_12 foreign carrier")
	}
	rowA := byCarrier[graphA.carrier]
	rowB := byCarrier[carrierB]
	if rowA.OnTimePickupDenominator != 2 || rowA.OnTimePickupNumerator != 2 || rowA.OnTimeDeliveryDenominator != 2 || rowA.OnTimeDeliveryNumerator != 1 {
		t.Fatalf("SRC03B carrier A %+v", rowA)
	}
	if rowB.OnTimePickupDenominator != 1 || rowB.OnTimePickupNumerator != 0 || rowB.OnTimeDeliveryDenominator != 1 || rowB.OnTimeDeliveryNumerator != 1 {
		t.Fatalf("SRC03B carrier B %+v", rowB)
	}
	if rowA.OnTimePickupDenominator+rowB.OnTimePickupDenominator+1 != got.OnTimePickupDenominator || rowA.OnTimePickupNumerator+rowB.OnTimePickupNumerator+1 != got.OnTimePickupNumerator {
		t.Fatal("SRC03B_10")
	}
	if rowA.OnTimeDeliveryDenominator+rowB.OnTimeDeliveryDenominator+1 != got.OnTimeDeliveryDenominator || rowA.OnTimeDeliveryNumerator+rowB.OnTimeDeliveryNumerator+1 != got.OnTimeDeliveryNumerator {
		t.Fatal("SRC03B_11")
	}
	foreign := readAnalyticsSourceV2(t, router, tenantB, tenantA)
	if foreign.TenantID != tenantB || foreign.ShipmentTotal != 1 || len(foreign.Carriers) != 1 || foreign.Carriers[0].CarrierCompanyID != graphB.carrier {
		t.Fatalf("SRC03B_12 %+v", foreign)
	}
	emptyID := uuid.New()
	empty := readAnalyticsSourceV2(t, router, emptyID, tenantA)
	if empty.TenantID != emptyID || empty.ShipmentTotal != 0 || empty.OnTimePickupDenominator != 0 || empty.OnTimePickupNumerator != 0 || empty.OnTimeDeliveryDenominator != 0 || empty.OnTimeDeliveryNumerator != 0 || len(empty.Carriers) != 0 {
		t.Fatalf("SRC03B_15 %+v", empty)
	}
	legacy := readAnalyticsSource(t, router, tenantA)
	if legacy.ShipmentTotal != 6 || legacy.OnTimeDeliveryDenominator != 4 || legacy.OnTimeDeliveryNumerator != 3 || legacy.OnTimePickupDenominator != 0 || legacy.OnTimePickupNumerator != 0 || legacy.Carriers != nil {
		t.Fatalf("SRC03B_14 %+v", legacy)
	}
	// AN-SEC-003/014/015: carrier scope is denied before SQL. carrier_company_id is not historical authority.
	expectAnalyticsSourceDenied(t, router, tenantA, domain.AnalyticsScopeCarrier, graphA.carrier)
	expectAnalyticsSourceDenied(t, router, tenantA, domain.AnalyticsScopeCarrier, carrierB)
	shipper := readAnalyticsSourceScoped(t, router, tenantA, domain.AnalyticsScopeShipper, graphA.shipper)
	if shipper.ShipmentTotal != 6 || shipper.OnTimePickupDenominator != 4 || shipper.OnTimePickupNumerator != 3 || shipper.OnTimeDeliveryDenominator != 4 || shipper.OnTimeDeliveryNumerator != 3 || len(shipper.Carriers) != 2 || shipper.ReturnCaseCount != 0 || shipper.RedirectCaseCount != 0 || shipper.DispositionScope != domain.DispositionScopeUnavailable {
		t.Fatalf("AN-SEC-002 %+v", shipper)
	}
	foreignShipper := seedCompany(t, env, tenantA, "SHIPPER", "Analytics other shipper")
	otherGraph := graphA
	otherGraph.shipper = foreignShipper
	insertAnalyticsOperationalShipment(t, env, tenantA, otherGraph, &carrierB, &equalAt, &equalAt, &equalAt, &equalAt, false)
	after := readAnalyticsSourceV2(t, router, tenantA, tenantB)
	if after.ShipmentTotal != 7 {
		t.Fatalf("tenant after extra shipper %+v", after)
	}
	stillOwn := readAnalyticsSourceScoped(t, router, tenantA, domain.AnalyticsScopeShipper, graphA.shipper)
	if stillOwn.ShipmentTotal != 6 || stillOwn.OnTimePickupDenominator != 4 || stillOwn.OnTimePickupNumerator != 3 || stillOwn.OnTimeDeliveryDenominator != 4 || stillOwn.OnTimeDeliveryNumerator != 3 || len(stillOwn.Carriers) != 2 {
		t.Fatalf("AN-SEC-004 own shipper %+v", stillOwn)
	}
	otherShipper := readAnalyticsSourceScoped(t, router, tenantA, domain.AnalyticsScopeShipper, foreignShipper)
	if otherShipper.ShipmentTotal != 1 || otherShipper.OnTimePickupDenominator != 1 || otherShipper.OnTimePickupNumerator != 1 || otherShipper.OnTimeDeliveryDenominator != 1 || otherShipper.OnTimeDeliveryNumerator != 1 || len(otherShipper.Carriers) != 1 || otherShipper.Carriers[0].CarrierCompanyID != carrierB {
		t.Fatalf("AN-SEC-004 other shipper %+v", otherShipper)
	}
	crossTenantShipper := readAnalyticsSourceScoped(t, router, tenantB, domain.AnalyticsScopeShipper, graphA.shipper)
	if crossTenantShipper.ShipmentTotal != 0 || len(crossTenantShipper.Carriers) != 0 || crossTenantShipper.OnTimePickupDenominator != 0 || crossTenantShipper.OnTimeDeliveryDenominator != 0 {
		t.Fatalf("AN-SEC-005 %+v", crossTenantShipper)
	}
	expectAnalyticsSourceDenied(t, router, tenantB, domain.AnalyticsScopeCarrier, graphA.carrier)
}

func expectAnalyticsSourceDenied(t *testing.T, router http.Handler, tenantID uuid.UUID, kind string, companyID uuid.UUID) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/internal/v1/analytics/operations-foundation-v2?tenant_id="+uuid.NewString(), nil)
	req.Header.Set("X-Internal-Service-Token", "analytics-source-caller")
	req.Header.Set("X-Internal-Service-Name", "analytics-service")
	req.Header.Set("X-Tenant-ID", tenantID.String())
	req.Header.Set("X-Company-ID", uuid.NewString())
	req.Header.Set("X-Analytics-Scope", kind)
	req.Header.Set("X-Analytics-Company-ID", companyID.String())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), `"shipmentTotal"`) {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func readAnalyticsSourceScoped(t *testing.T, router http.Handler, tenantID uuid.UUID, kind string, companyID uuid.UUID) domain.OperationsAnalyticsSourceSnapshot {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/internal/v1/analytics/operations-foundation-v2?tenant_id="+uuid.NewString(), nil)
	req.Header.Set("X-Internal-Service-Token", "analytics-source-caller")
	req.Header.Set("X-Internal-Service-Name", "analytics-service")
	req.Header.Set("X-Tenant-ID", tenantID.String())
	req.Header.Set("X-Company-ID", uuid.NewString())
	req.Header.Set("X-Analytics-Scope", kind)
	req.Header.Set("X-Analytics-Company-ID", companyID.String())
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var snap domain.OperationsAnalyticsSourceSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	return snap
}

func readAnalyticsSourceV2(t *testing.T, router http.Handler, tenantID, spoofed uuid.UUID) domain.OperationsAnalyticsSourceSnapshot {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/internal/v1/analytics/operations-foundation-v2?tenant_id="+spoofed.String(), nil)
	req.Header.Set("X-Internal-Service-Token", "analytics-source-caller")
	req.Header.Set("X-Internal-Service-Name", "analytics-service")
	req.Header.Set("X-Tenant-ID", tenantID.String())
	req.Header.Set("X-Analytics-Scope", domain.AnalyticsScopeTenant)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	for _, forbidden := range []string{"latePickupCount", "lateDeliveryCount", "sourceObservedAt", "OPS_"} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Fatalf("body %s", rec.Body.String())
		}
	}
	var snap domain.OperationsAnalyticsSourceSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.TenantID != tenantID {
		t.Fatalf("spoofed tenant applied: %s", snap.TenantID)
	}
	return snap
}

func insertAnalyticsOperationalShipment(t *testing.T, env *execEnv, tenantID uuid.UUID, graph analyticsGraph, carrier *uuid.UUID, plannedPickup, actualPickup, plannedDelivery, actualDelivery *time.Time, deleted bool) {
	t.Helper()
	orderID := uuid.New()
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO transport.transport_orders (
			id, tenant_id, order_number, status, shipper_company_id, consignee_company_id,
			origin_location_id, destination_location_id, transport_mode
		) VALUES ($1,$2,$3,'ASSIGNED',$4,$5,$6,$7,'ROAD')
	`, orderID, tenantID, "TO-"+orderID.String()[:8], graph.shipper, graph.consignee, graph.origin, graph.dest); err != nil {
		t.Fatal(err)
	}
	shipmentID := uuid.New()
	var deletedAt *time.Time
	if deleted {
		at := time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC)
		deletedAt = &at
	}
	if _, err := env.pool.Exec(env.ctx, `
		INSERT INTO transport.shipments (
			id, tenant_id, shipment_number, transport_order_id, shipper_company_id, consignee_company_id,
			carrier_company_id, origin_location_id, destination_location_id, cargo_id, transport_mode, status,
			planned_pickup_at, actual_pickup_at, planned_delivery_at, actual_delivery_at, deleted_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'ROAD','DELIVERED',$11,$12,$13,$14,$15,1)
	`, shipmentID, tenantID, "SHP-"+shipmentID.String()[:8], orderID, graph.shipper, graph.consignee, carrier, graph.origin, graph.dest, graph.cargo, plannedPickup, actualPickup, plannedDelivery, actualDelivery, deletedAt); err != nil {
		t.Fatal(err)
	}
}

func assertAnalyticsIndexPlan(t *testing.T, env *execEnv, tenantID uuid.UUID) {
	t.Helper()
	tx, err := env.pool.Begin(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(env.ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(env.ctx, `EXPLAIN `+repository.OperationsAnalyticsSourceStatement, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(line)
		plan.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	text := plan.String()
	if strings.Contains(text, "Seq Scan on shipments") || strings.Contains(text, "Seq Scan on delivery_disposition_cases") {
		t.Fatalf("aggregate cannot use a tenant index:\n%s", text)
	}
	if !strings.Contains(text, "Index") {
		t.Fatalf("plan has no index:\n%s", text)
	}
	t.Logf("analytics source plan:\n%s", text)
}
