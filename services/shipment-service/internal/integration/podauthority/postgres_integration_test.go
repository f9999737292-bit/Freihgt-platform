//go:build integration

package podauthority_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/freight-platform/shipment-service/internal/podauthority"
)

func TestC1ShipmentResourceAuthorityPostgres(t *testing.T) {
	pool := setupC1Postgres(t)
	ctx := context.Background()
	var version, dbName string
	if err := pool.QueryRow(ctx, `SELECT current_setting('server_version'), current_database()`).Scan(&version, &dbName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dbName, "c1_auth_") {
		t.Fatalf("refusing non-isolated database %s", dbName)
	}
	t.Logf("POSTGRES_VERSION=%s TEST_DATABASE_ISOLATED=%s", version, dbName)
	if _, err := pool.Exec(ctx, fixtureSchema); err != nil {
		t.Fatal(err)
	}

	t.Run("C1-001 valid proof", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{})
		proof, err := fx.service.ProveAction(ctx, podauthority.ActionQuery{
			OperatingTenantID: fx.operatingTenant,
			ExecutionID:       fx.executionID,
			ExecutionActionID: fx.actionID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if proof.ShipmentID != fx.shipmentID || proof.DocumentTenantID != fx.operatingTenant || proof.ShipmentTenantID == fx.operatingTenant {
			t.Fatalf("C1-004 proof = %+v", proof)
		}
		if proof.DriverID != fx.driverID || proof.VehicleID != fx.vehicleID || proof.ActionVersion != 2 {
			t.Fatalf("pins = %+v", proof)
		}
	})

	t.Run("C1-003 wrong action", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{})
		_, err := fx.service.ProveAction(ctx, podauthority.ActionQuery{
			OperatingTenantID: fx.operatingTenant,
			ExecutionID:       fx.executionID,
			ExecutionActionID: uuid.New(),
		})
		if podauthority.Reason(err) != podauthority.ReasonAuthorityDenied {
			t.Fatal(err)
		}
	})

	t.Run("C1-004 shipment tenant is not operating tenant", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{})
		_, err := fx.service.ProveAction(ctx, podauthority.ActionQuery{
			OperatingTenantID: fx.shipmentTenant,
			ExecutionID:       fx.executionID,
			ExecutionActionID: fx.actionID,
		})
		if podauthority.Reason(err) != podauthority.ReasonAuthorityDenied {
			t.Fatal(err)
		}
	})

	t.Run("C1-005 missing carrier", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{nullSourceCarrier: true})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonCarrierMissing {
			t.Fatal(err)
		}
	})

	t.Run("C1-006 missing driver", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{nullDriver: true})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonDriverMissing {
			t.Fatal(err)
		}
	})

	t.Run("C1-007 missing vehicle", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{nullVehicle: true})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonVehicleMissing {
			t.Fatal(err)
		}
	})

	t.Run("C1-008 revoked relationship", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{relationshipStatus: "REVOKED"})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonRelationshipRevoked {
			t.Fatal(err)
		}
	})

	t.Run("C1-009 stale relationship version", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{staleVersion: true})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonRelationshipVersionStale {
			t.Fatal(err)
		}
	})

	t.Run("C1-010 inactive revision", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{revisionStatus: "SUPERSEDED"})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonRevisionInactive {
			t.Fatal(err)
		}
	})

	t.Run("C1-011 cancelled shipment", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{shipmentStatus: "CANCELLED"})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonShipmentCancelled {
			t.Fatal(err)
		}
	})

	t.Run("C1-012 invalid action", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{actionStatus: "COMPLETED"})
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonActionIneligible {
			t.Fatal(err)
		}
	})

	t.Run("C1-017 revoke before a later proof", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{})
		if _, err := fx.service.ProveAction(ctx, fx.query()); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE company.carrier_relationship_heads SET status = 'REVOKED' WHERE relationship_id = $1`, fx.relationshipID); err != nil {
			t.Fatal(err)
		}
		_, err := fx.service.ProveAction(ctx, fx.query())
		if podauthority.Reason(err) != podauthority.ReasonRelationshipRevoked {
			t.Fatal(err)
		}
	})

	t.Run("evidence read fails closed", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{})
		present, err := fx.service.EvidencePresent(ctx, fx.operatingTenant, fx.executionID, fx.actionID)
		if err != nil || present {
			t.Fatalf("present=%v err=%v", present, err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO documents.pod_delivery_action_evidence (operating_tenant_id, execution_id, execution_action_id)
			VALUES ($1, $2, $3)
		`, fx.operatingTenant, fx.executionID, fx.actionID); err != nil {
			t.Fatal(err)
		}
		present, err = fx.service.EvidencePresent(ctx, fx.operatingTenant, fx.executionID, fx.actionID)
		if err != nil || !present {
			t.Fatalf("present=%v err=%v", present, err)
		}
	})

	t.Run("parent foreign shipment denied", func(t *testing.T) {
		fx := seedGraph(t, pool, graph{})
		_, err := fx.service.ProveParent(ctx, fx.shipmentTenant, uuid.New(), fx.shipperID)
		if podauthority.Reason(err) != podauthority.ReasonAuthorityDenied {
			t.Fatal(err)
		}
		proof, err := fx.service.ProveParent(ctx, fx.shipmentTenant, fx.shipmentID, fx.shipperID)
		if err != nil || proof.Authority != "parent_shipment" {
			t.Fatal(err)
		}
	})
}

type graph struct {
	nullSourceCarrier  bool
	nullDriver         bool
	nullVehicle        bool
	relationshipStatus string
	staleVersion       bool
	revisionStatus     string
	shipmentStatus     string
	actionStatus       string
}

type fixture struct {
	service         *podauthority.Service
	shipmentID      uuid.UUID
	shipmentTenant  uuid.UUID
	operatingTenant uuid.UUID
	executionID     uuid.UUID
	actionID        uuid.UUID
	driverID        uuid.UUID
	vehicleID       uuid.UUID
	relationshipID  uuid.UUID
	shipperID       uuid.UUID
}

func (f fixture) query() podauthority.ActionQuery {
	return podauthority.ActionQuery{
		OperatingTenantID: f.operatingTenant,
		ExecutionID:       f.executionID,
		ExecutionActionID: f.actionID,
	}
}

func seedGraph(t *testing.T, pool *pgxpool.Pool, g graph) fixture {
	t.Helper()
	fx := fixture{
		service:         podauthority.NewService(podauthority.NewPostgresStore(pool), nil),
		shipmentID:      uuid.New(),
		shipmentTenant:  uuid.New(),
		operatingTenant: uuid.New(),
		executionID:     uuid.New(),
		actionID:        uuid.New(),
		driverID:        uuid.New(),
		vehicleID:       uuid.New(),
		relationshipID:  uuid.New(),
		shipperID:       uuid.New(),
	}
	consignee := uuid.New()
	source := uuid.New()
	operatingCarrier := uuid.New()
	revisionID := uuid.New()
	stopID := uuid.New()
	cargoID := uuid.New()
	versionID := uuid.New()
	headVersion := versionID
	if g.staleVersion {
		headVersion = uuid.New()
	}
	if g.relationshipStatus == "" {
		g.relationshipStatus = "ACTIVE"
	}
	if g.revisionStatus == "" {
		g.revisionStatus = "ACTIVE"
	}
	if g.shipmentStatus == "" {
		g.shipmentStatus = "IN_TRANSIT"
	}
	if g.actionStatus == "" {
		g.actionStatus = "PENDING"
	}
	var sourceArg any = source
	if g.nullSourceCarrier {
		sourceArg = nil
	}
	var driverArg any = fx.driverID
	if g.nullDriver {
		driverArg = nil
	}
	var vehicleArg any = fx.vehicleID
	if g.nullVehicle {
		vehicleArg = nil
	}
	ctx := context.Background()
	statements := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO transport.shipments (id, tenant_id, status, shipper_company_id, consignee_company_id, carrier_company_id)
			VALUES ($1,$2,$3,$4,$5,$6)`, []any{fx.shipmentID, fx.shipmentTenant, g.shipmentStatus, fx.shipperID, consignee, sourceArg}},
		{`INSERT INTO transport.transport_executions (id, operating_tenant_id, carrier_company_id, vehicle_id, driver_id, current_revision_id)
			VALUES ($1,$2,$3,$4,$5,$6)`, []any{fx.executionID, fx.operatingTenant, operatingCarrier, vehicleArg, driverArg, revisionID}},
		{`INSERT INTO transport.transport_execution_revisions (id, execution_id, operating_tenant_id, status)
			VALUES ($1,$2,$3,$4)`, []any{revisionID, fx.executionID, fx.operatingTenant, g.revisionStatus}},
		{`INSERT INTO transport.transport_execution_stops (id, execution_id, operating_tenant_id)
			VALUES ($1,$2,$3)`, []any{stopID, fx.executionID, fx.operatingTenant}},
		{`INSERT INTO transport.transport_execution_actions (id, execution_stop_id, shipment_id, shipment_tenant_id, cargo_id, action_type, status, version)
			VALUES ($1,$2,$3,$4,$5,'DELIVERY',$6,2)`, []any{fx.actionID, stopID, fx.shipmentID, fx.shipmentTenant, cargoID, g.actionStatus}},
		{`INSERT INTO transport.transport_execution_active_shipments (shipment_tenant_id, shipment_id, execution_id)
			VALUES ($1,$2,$3)`, []any{fx.shipmentTenant, fx.shipmentID, fx.executionID}},
		{`INSERT INTO transport.transport_execution_revision_actions (revision_id, action_id)
			VALUES ($1,$2)`, []any{revisionID, fx.actionID}},
		{`INSERT INTO transport.transport_execution_carrier_relationship_pins (
			execution_revision_id, shipment_tenant_id, shipment_id, source_company_id, relationship_id, relationship_version_id, operating_carrier_company_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, []any{revisionID, fx.shipmentTenant, fx.shipmentID, source, fx.relationshipID, versionID, operatingCarrier}},
		{`INSERT INTO company.carrier_relationship_heads (relationship_id, status, current_version_id)
			VALUES ($1,$2,$3)`, []any{fx.relationshipID, g.relationshipStatus, headVersion}},
	}
	for _, stmt := range statements {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	if !g.nullDriver {
		if _, err := pool.Exec(ctx, `INSERT INTO transport.drivers (id, tenant_id, carrier_company_id, status) VALUES ($1,$2,$3,'ACTIVE')`, fx.driverID, fx.operatingTenant, operatingCarrier); err != nil {
			t.Fatal(err)
		}
	}
	if !g.nullVehicle {
		if _, err := pool.Exec(ctx, `INSERT INTO transport.vehicles (id, tenant_id, carrier_company_id, status) VALUES ($1,$2,$3,'ACTIVE')`, fx.vehicleID, fx.operatingTenant, operatingCarrier); err != nil {
			t.Fatal(err)
		}
	}
	return fx
}

func setupC1Postgres(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	t.Cleanup(cancel)
	adminURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if adminURL == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("TEST_DATABASE_URL is required in CI")
		}
		adminURL = startEmbedded(t)
	}
	dbName := "c1_auth_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	testURL, cleanup := createIsolatedDatabase(t, ctx, adminURL, dbName)
	t.Cleanup(cleanup)
	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func startEmbedded(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Port(uint32(port)).
		RuntimePath(filepath.Join(t.TempDir(), "pg-runtime")).
		DataPath(filepath.Join(t.TempDir(), "pg-data")).
		Database("postgres").
		Username("freight").
		Password("freight").
		Version(embeddedpostgres.V16))
	if err := pg.Start(); err != nil {
		t.Fatalf("start embedded postgres: %v", err)
	}
	t.Cleanup(func() { _ = pg.Stop() })
	return fmt.Sprintf("postgres://freight:freight@127.0.0.1:%d/postgres?sslmode=disable", port)
}

func createIsolatedDatabase(t *testing.T, ctx context.Context, adminURL, dbName string) (string, func()) {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	adminDB := cfg.ConnConfig.Database
	if adminDB == "" {
		adminDB = "postgres"
	}
	adminCfg := cfg.Copy()
	adminCfg.ConnConfig.Database = adminDB
	admin, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	testCfg := cfg.Copy()
	testCfg.ConnConfig.Database = dbName
	testURL := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		testCfg.ConnConfig.User, testCfg.ConnConfig.Password, testCfg.ConnConfig.Host, testCfg.ConnConfig.Port, dbName)
	return testURL, func() {
		cadmin, err := pgxpool.NewWithConfig(context.Background(), adminCfg)
		if err != nil {
			return
		}
		defer cadmin.Close()
		_, _ = cadmin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
	}
}

const fixtureSchema = `
CREATE SCHEMA IF NOT EXISTS transport;
CREATE SCHEMA IF NOT EXISTS company;
CREATE SCHEMA IF NOT EXISTS documents;
CREATE TABLE IF NOT EXISTS transport.shipments (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    status text NOT NULL,
    deleted_at timestamptz,
    shipper_company_id uuid NOT NULL,
    consignee_company_id uuid NOT NULL,
    carrier_company_id uuid
);
CREATE TABLE IF NOT EXISTS transport.transport_executions (
    id uuid PRIMARY KEY,
    operating_tenant_id uuid NOT NULL,
    carrier_company_id uuid NOT NULL,
    vehicle_id uuid,
    driver_id uuid,
    current_revision_id uuid
);
CREATE TABLE IF NOT EXISTS transport.transport_execution_revisions (
    id uuid PRIMARY KEY,
    execution_id uuid NOT NULL,
    operating_tenant_id uuid NOT NULL,
    status text NOT NULL
);
CREATE TABLE IF NOT EXISTS transport.transport_execution_stops (
    id uuid PRIMARY KEY,
    execution_id uuid NOT NULL,
    operating_tenant_id uuid NOT NULL
);
CREATE TABLE IF NOT EXISTS transport.transport_execution_actions (
    id uuid PRIMARY KEY,
    execution_stop_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    shipment_tenant_id uuid NOT NULL,
    cargo_id uuid NOT NULL,
    action_type text NOT NULL,
    status text NOT NULL,
    version integer NOT NULL
);
CREATE TABLE IF NOT EXISTS transport.transport_execution_active_shipments (
    shipment_tenant_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    execution_id uuid NOT NULL,
    PRIMARY KEY (shipment_tenant_id, shipment_id)
);
CREATE TABLE IF NOT EXISTS transport.transport_execution_revision_actions (
    revision_id uuid NOT NULL,
    action_id uuid NOT NULL
);
CREATE TABLE IF NOT EXISTS transport.transport_execution_carrier_relationship_pins (
    execution_revision_id uuid NOT NULL,
    shipment_tenant_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    source_company_id uuid NOT NULL,
    relationship_id uuid NOT NULL,
    relationship_version_id uuid NOT NULL,
    operating_carrier_company_id uuid NOT NULL
);
CREATE TABLE IF NOT EXISTS company.carrier_relationship_heads (
    relationship_id uuid PRIMARY KEY,
    status text NOT NULL,
    current_version_id uuid NOT NULL
);
CREATE TABLE IF NOT EXISTS transport.drivers (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    carrier_company_id uuid NOT NULL,
    status text NOT NULL,
    deleted_at timestamptz
);
CREATE TABLE IF NOT EXISTS transport.vehicles (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    carrier_company_id uuid NOT NULL,
    status text NOT NULL,
    deleted_at timestamptz
);
CREATE TABLE IF NOT EXISTS documents.pod_delivery_action_evidence (
    operating_tenant_id uuid NOT NULL,
    execution_id uuid NOT NULL,
    execution_action_id uuid NOT NULL
);
`
