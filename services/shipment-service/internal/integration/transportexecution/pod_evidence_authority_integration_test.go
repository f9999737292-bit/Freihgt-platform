//go:build integration

package transportexecution

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/shipment-service/internal/domain"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/freight-platform/shipment-service/internal/repository"
	"github.com/freight-platform/shipment-service/internal/service"
)

const a2cEvidenceSchema = `
CREATE TABLE documents.pod_delivery_action_upload_intent (
    id uuid PRIMARY KEY,
    document_tenant_id uuid NOT NULL,
    operating_tenant_id uuid NOT NULL,
    execution_id uuid NOT NULL,
    execution_action_id uuid NOT NULL,
    execution_stop_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    shipment_tenant_id uuid NOT NULL,
    cargo_id uuid NOT NULL,
    status varchar(32) NOT NULL CHECK (status IN ('pending', 'uploaded', 'completed')),
    CONSTRAINT a2c_intent_tenant_eq CHECK (document_tenant_id = operating_tenant_id)
);
CREATE TABLE documents.pod_delivery_action_evidence (
    id uuid PRIMARY KEY,
    upload_intent_id uuid NOT NULL REFERENCES documents.pod_delivery_action_upload_intent (id),
    document_tenant_id uuid NOT NULL,
    operating_tenant_id uuid NOT NULL,
    execution_id uuid NOT NULL,
    execution_action_id uuid NOT NULL,
    execution_stop_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    shipment_tenant_id uuid NOT NULL,
    cargo_id uuid NOT NULL,
    document_id uuid NOT NULL REFERENCES documents.documents (id),
    CONSTRAINT a2c_evidence_tenant_eq CHECK (document_tenant_id = operating_tenant_id)
);
`

const a2cRoles = `
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'shipment_runtime') THEN
        CREATE ROLE shipment_runtime NOLOGIN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'a2c_no_execute') THEN
        CREATE ROLE a2c_no_execute NOLOGIN;
    END IF;
END $$;
GRANT USAGE ON SCHEMA transport, documents TO shipment_runtime;
`

func TestC1R1PODLifecycleA2C(t *testing.T) {
	env := startPostgres(t)
	commandTestCtx = env.ctx
	if _, err := env.pool.Exec(env.ctx, c1r1Schema); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(env.ctx, a2cEvidenceSchema); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(podauthority.CommandEvidenceQuery), "http") {
		t.Fatal("A2C-010 evidence query contains an HTTP target")
	}
	subject := podauthority.EvidenceSubject{
		OperatingTenantID: uuid.New(),
		ExecutionID:       uuid.New(),
		ExecutionActionID: uuid.New(),
		ShipmentID:        uuid.New(),
		ShipmentTenantID:  uuid.New(),
		CargoID:           uuid.New(),
	}
	if _, err := (podauthority.CommandEvidenceAuthority{}).CompletedEvidence(context.Background(), subject); err == nil {
		t.Fatal("A2C-008 missing transaction was accepted")
	}
	tx, err := env.pool.Begin(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if present, err := (podauthority.CommandEvidenceAuthority{}).CompletedEvidence(podauthority.ContextWithQuerier(env.ctx, tx), subject); present || err == nil {
		t.Fatal("A2C-007 missing function was accepted")
	}
	_ = tx.Rollback(env.ctx)

	if _, err := env.pool.Exec(env.ctx, a2cRoles); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(env.ctx, podauthority.EvidenceFunctionSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := env.pool.Exec(env.ctx, podauthority.EvidenceFunctionPrivilegeSQL); err != nil {
		t.Fatal(err)
	}

	protected := guardedCommands(env, podauthority.CommandEvidenceAuthority{})
	legacy := service.NewTransportExecutionCommandService(repository.NewTransportExecutionCommandRepository(env.pool))
	when := time.Date(2026, 10, 6, 8, 0, 0, 0, time.UTC)

	t.Run("A2C-001-006 completed evidence pins", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when)
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		key := "a2c-missing-" + fx.execution.String()
		denyDelivery(t, env, protected, fx, 2, 0, key, when.Add(20*time.Minute), domain.ReasonPODEvidenceRequired)
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, key)

		insertA2CEvidence(t, env, pin, uuid.New(), pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", false)
		denyDelivery(t, env, protected, fx, 2, 0, "a2c-tenant-"+fx.execution.String(), when.Add(21*time.Minute), domain.ReasonPODEvidenceRequired)
		insertA2CEvidence(t, env, pin, fx.operating, uuid.New(), pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", false)
		denyDelivery(t, env, protected, fx, 2, 0, "a2c-execution-"+fx.execution.String(), when.Add(22*time.Minute), domain.ReasonPODEvidenceRequired)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, uuid.New(), pin.shipment, pin.tenant, pin.cargo, "completed", false)
		denyDelivery(t, env, protected, fx, 2, 0, "a2c-action-"+fx.execution.String(), when.Add(23*time.Minute), domain.ReasonPODEvidenceRequired)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, uuid.New(), pin.tenant, pin.cargo, "completed", false)
		denyDelivery(t, env, protected, fx, 2, 0, "a2c-shipment-"+fx.execution.String(), when.Add(24*time.Minute), domain.ReasonPODEvidenceRequired)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, uuid.New(), "completed", false)
		denyDelivery(t, env, protected, fx, 2, 0, "a2c-cargo-"+fx.execution.String(), when.Add(25*time.Minute), domain.ReasonPODEvidenceRequired)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "pending", false)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "uploaded", false)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", true)
		denyDelivery(t, env, protected, fx, 2, 0, "a2c-incomplete-"+fx.execution.String(), when.Add(26*time.Minute), domain.ReasonPODEvidenceRequired)
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, "a2c-incomplete-"+fx.execution.String())

		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", false)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "a2c-valid-"+fx.execution.String(), when.Add(27*time.Minute))
		if res.ShipmentStatus != domain.ShipmentStatusDelivered || res.ActionStatus != domain.ActionStatusCompleted || res.EvidenceID == nil {
			t.Fatalf("A2C-001 status=%s action=%s", res.ShipmentStatus, res.ActionStatus)
		}
		version := actionVersionOf(t, env, pin.id)
		second := confirmDelivery(t, env, protected, fx, 2, 0, "a2c-repeat-"+fx.execution.String(), when.Add(28*time.Minute))
		if second.EvidenceID == nil || *second.EvidenceID != *res.EvidenceID || actionVersionOf(t, env, pin.id) != version {
			t.Fatal("repeat confirm duplicated the completion")
		}
		if evidenceCount(t, env, fx.ships[0].shipmentID, domain.CargoEvidenceUnloaded) != 1 {
			t.Fatal("repeat confirm wrote a second unloaded row")
		}
	})

	t.Run("A2C-007 privilege boundary", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", false)
		subject := podauthority.EvidenceSubject{
			OperatingTenantID: fx.operating,
			ExecutionID:       pin.execution,
			ExecutionActionID: pin.id,
			ShipmentID:        pin.shipment,
			ShipmentTenantID:  pin.tenant,
			CargoID:           pin.cargo,
		}
		deniedTx, err := env.pool.Begin(env.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = deniedTx.Rollback(env.ctx) }()
		if _, err := deniedTx.Exec(env.ctx, `SET LOCAL ROLE a2c_no_execute`); err != nil {
			t.Fatal(err)
		}
		if present, err := (podauthority.CommandEvidenceAuthority{}).CompletedEvidence(podauthority.ContextWithQuerier(env.ctx, deniedTx), subject); present || err == nil {
			t.Fatal("A2C-007 role without EXECUTE was accepted")
		}
		_ = deniedTx.Rollback(env.ctx)

		tableTx, err := env.pool.Begin(env.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tableTx.Exec(env.ctx, `SET LOCAL ROLE shipment_runtime`); err != nil {
			_ = tableTx.Rollback(env.ctx)
			t.Fatal(err)
		}
		var n int
		if err := tableTx.QueryRow(env.ctx, `SELECT count(*) FROM documents.pod_delivery_action_evidence`).Scan(&n); err == nil {
			_ = tableTx.Rollback(env.ctx)
			t.Fatal("shipment_runtime selected the evidence table")
		}
		_ = tableTx.Rollback(env.ctx)

		fnTx, err := env.pool.Begin(env.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = fnTx.Rollback(env.ctx) }()
		if _, err := fnTx.Exec(env.ctx, `SET LOCAL ROLE shipment_runtime`); err != nil {
			t.Fatal(err)
		}
		var present bool
		if err := fnTx.QueryRow(env.ctx, podauthority.CommandEvidenceQuery, subject.OperatingTenantID, subject.ExecutionID, subject.ExecutionActionID, subject.ShipmentID, subject.ShipmentTenantID, subject.CargoID).Scan(&present); err != nil || !present {
			t.Fatalf("A2C-007 function present=%v err=%v", present, err)
		}
		if actionStatusOf(t, env, pin.id) != domain.ActionStatusPending {
			t.Fatal("A2C-007 privilege probes completed the delivery")
		}
	})

	t.Run("A2C-009-012 resources rollback and cancellation", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(2*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		for i := 0; i < 10; i++ {
			denyDelivery(t, env, protected, fx, 2, 0, "a2c-pool-"+fx.execution.String()+"-"+uuid.NewString(), when.Add(time.Duration(120+i)*time.Minute), domain.ReasonPODEvidenceRequired)
		}
		if got := env.pool.Stat().AcquiredConns(); got != 0 {
			t.Fatalf("A2C-009 acquired %d", got)
		}
		cancelled, cancel := context.WithCancel(env.ctx)
		cancel()
		if _, err := protected.Execute(cancelled, fx.driverCmd(domain.CommandConfirmDelivery, 2, 0, "a2c-cancel-"+fx.execution.String(), when.Add(140*time.Minute), stopVersion(t, env, fx.stops[2]), "")); err == nil {
			t.Fatal("A2C-012 cancelled confirm succeeded")
		}
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, "a2c-cancel-"+fx.execution.String())
		if env.pool.Stat().AcquiredConns() != 0 {
			t.Fatal("A2C-012 cancellation held a connection")
		}
	})

	t.Run("A2C-011 concurrent confirm", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(3*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", false)
		version := stopVersion(t, env, fx.stops[2])
		var wg sync.WaitGroup
		results := make([]domain.ExecutionCommandResult, 2)
		errs := make([]error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i], errs[i] = protected.Execute(env.ctx, fx.driverCmd(domain.CommandConfirmDelivery, 2, 0, "a2c-concurrent-"+fx.execution.String()+"-"+string(rune('a'+i)), when.Add(200*time.Minute), version, ""))
			}(i)
		}
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("A2C-011 errs %v %v", errs[0], errs[1])
		}
		if results[0].EvidenceID == nil || results[1].EvidenceID == nil || *results[0].EvidenceID != *results[1].EvidenceID {
			t.Fatal("A2C-011 concurrent confirms diverged")
		}
		if evidenceCount(t, env, fx.ships[0].shipmentID, domain.CargoEvidenceUnloaded) != 1 || actionVersionOf(t, env, pin.id) != pin.version+1 {
			t.Fatal("A2C-011 wrote more than one completion")
		}
	})

	t.Run("A2C-013 optional preserved", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(4*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(false), "", &fx.revision)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "a2c-optional-"+fx.execution.String(), when.Add(260*time.Minute))
		if res.ShipmentStatus != domain.ShipmentStatusDelivered || res.ActionStatus != domain.ActionStatusCompleted {
			t.Fatalf("A2C-013 status=%s action=%s", res.ShipmentStatus, res.ActionStatus)
		}
	})

	t.Run("A2C-014 multi-stop and multi-cargo", func(t *testing.T) {
		fx := deliveryRoute(t, env, protected, when.Add(5*time.Hour))
		c1r1ServiceStop(t, env, protected, fx, 2, "a2c-ms2-"+fx.execution.String(), when.Add(310*time.Minute))
		first := actionPinOf(t, env, fx.actions[2][0])
		second := actionPinOf(t, env, fx.actions[3][0])
		insertPODDecision(t, env, fx, first, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertPODDecision(t, env, fx, second, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertA2CEvidence(t, env, first, fx.operating, first.execution, first.id, first.shipment, first.tenant, first.cargo, "completed", false)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "a2c-ms-first-"+fx.execution.String(), when.Add(313*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted || res.ShipmentStatus == domain.ShipmentStatusDelivered {
			t.Fatalf("A2C-014 first action=%s shipment=%s", res.ActionStatus, res.ShipmentStatus)
		}
		mustExec(t, protected, fx.driverCmd(domain.CommandCompleteStop, 2, -1, "a2c-ms-complete-"+fx.execution.String(), when.Add(314*time.Minute), stopVersion(t, env, fx.stops[2]), ""))
		c1r1ServiceStop(t, env, protected, fx, 3, "a2c-ms3-"+fx.execution.String(), when.Add(315*time.Minute))
		denyDelivery(t, env, protected, fx, 3, 0, "a2c-ms-second-"+fx.execution.String(), when.Add(318*time.Minute), domain.ReasonPODEvidenceRequired)
		insertA2CEvidence(t, env, second, fx.operating, second.execution, second.id, second.shipment, second.tenant, second.cargo, "completed", false)
		res = confirmDelivery(t, env, protected, fx, 3, 0, "a2c-ms-second-ok-"+fx.execution.String(), when.Add(319*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted || res.ShipmentStatus != domain.ShipmentStatusDelivered {
			t.Fatalf("A2C-014 second action=%s shipment=%s", res.ActionStatus, res.ShipmentStatus)
		}

		cargos := reachTwoCargoUnloading(t, env, protected, when.Add(6*time.Hour))
		cargoA := actionPinOf(t, env, cargos.actions[2][0])
		cargoB := actionPinOf(t, env, cargos.actions[2][1])
		insertPODDecision(t, env, cargos, cargoA, 1, "KNOWN", c1r1Bool(true), "POD", &cargos.revision)
		insertPODDecision(t, env, cargos, cargoB, 1, "KNOWN", c1r1Bool(true), "POD", &cargos.revision)
		insertA2CEvidence(t, env, cargoA, cargos.operating, cargoA.execution, cargoA.id, cargoA.shipment, cargoA.tenant, cargoA.cargo, "completed", false)
		res = confirmDelivery(t, env, protected, cargos, 2, 0, "a2c-cargo-a-"+cargos.execution.String(), when.Add(380*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted || shipmentStatus(t, env, cargos.ships[0].shipmentID, cargos.ships[0].tenantID) != domain.ShipmentStatusDelivered {
			t.Fatal("A2C-014 cargo A did not complete")
		}
		denyDelivery(t, env, protected, cargos, 2, 1, "a2c-cargo-b-"+cargos.execution.String(), when.Add(381*time.Minute), domain.ReasonPODEvidenceRequired)
		if actionStatusOf(t, env, cargoB.id) != domain.ActionStatusPending {
			t.Fatal("A2C-014 cargo A evidence completed cargo B")
		}
	})

	t.Run("A2C-015 return cargo does not complete the original delivery", func(t *testing.T) {
		fx := reachTwoCargoUnloading(t, env, protected, when.Add(7*time.Hour))
		original := actionPinOf(t, env, fx.actions[2][0])
		returned := actionPinOf(t, env, fx.actions[2][1])
		insertPODDecision(t, env, fx, original, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertA2CEvidence(t, env, original, fx.operating, original.execution, returned.id, returned.shipment, returned.tenant, returned.cargo, "completed", false)
		key := "a2c-return-" + fx.execution.String()
		denyDelivery(t, env, protected, fx, 2, 0, key, when.Add(440*time.Minute), domain.ReasonPODEvidenceRequired)
		assertNoDeliveryMutation(t, env, fx.ships[0], original, key)
		if actionStatusOf(t, env, returned.id) != domain.ActionStatusPending {
			t.Fatal("A2C-015 return evidence completed the return action without its own confirm")
		}
		var disposition *string
		if err := env.pool.QueryRow(env.ctx, `SELECT to_regclass('transport.delivery_disposition_cases')::text`).Scan(&disposition); err != nil {
			t.Fatal(err)
		}
		if disposition != nil {
			t.Fatal("A2C-015 unexpectedly found disposition tables in the command harness")
		}
	})

	t.Run("A2C-016 legacy and pickup stay outside the guard", func(t *testing.T) {
		fx := reachUnloading(t, env, legacy, when.Add(8*time.Hour))
		res := mustExec(t, legacy, fx.driverCmd(domain.CommandConfirmDelivery, 2, 0, "a2c-legacy-"+fx.execution.String(), when.Add(490*time.Minute), stopVersion(t, env, fx.stops[2]), ""))
		if res.ShipmentStatus != domain.ShipmentStatusDelivered || res.ActionStatus != domain.ActionStatusCompleted {
			t.Fatalf("A2C-016 legacy status=%s action=%s", res.ShipmentStatus, res.ActionStatus)
		}
		pickup := newFixture(t, env, []string{domain.ShipmentStatusPickupSlotBooked}, [][]actionSpec{{{0, domain.ActionTypePickup}}})
		skipStart(t, env, protected, pickup, when.Add(9*time.Hour))
		c1r1ServiceStop(t, env, protected, pickup, 1, "a2c-pickup-stop-"+pickup.execution.String(), when.Add(541*time.Minute))
		pin := actionPinOf(t, env, pickup.actions[1][0])
		insertPODDecision(t, env, pickup, pin, 1, "KNOWN", c1r1Bool(true), "POD", &pickup.revision)
		res = mustExec(t, protected, pickup.driverCmd(domain.CommandConfirmPickup, 1, 0, "a2c-pickup-"+pickup.execution.String(), when.Add(544*time.Minute), stopVersion(t, env, pickup.stops[1]), ""))
		if res.ActionStatus != domain.ActionStatusCompleted {
			t.Fatal("A2C-016 pickup was blocked")
		}
	})
}

func insertA2CEvidence(t *testing.T, env *execEnv, pin actionPin, operating, execution, action, shipment, shipmentTenant, cargo uuid.UUID, intentStatus string, deleted bool) {
	t.Helper()
	documentID := uuid.New()
	owner := uuid.New()
	_, err := env.pool.Exec(env.ctx, `
		INSERT INTO documents.documents (
			id, tenant_id, document_number, document_type, document_status, owner_company_id
		) VALUES ($1,$2,$3,'POD','DRAFT',$4)
	`, documentID, operating, "a2c-"+documentID.String(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if deleted {
		if _, err := env.pool.Exec(env.ctx, `UPDATE documents.documents SET deleted_at = now() WHERE id = $1`, documentID); err != nil {
			t.Fatal(err)
		}
	}
	intentID := uuid.New()
	_, err = env.pool.Exec(env.ctx, `
		INSERT INTO documents.pod_delivery_action_upload_intent (
			id, document_tenant_id, operating_tenant_id, execution_id, execution_action_id,
			execution_stop_id, shipment_id, shipment_tenant_id, cargo_id, status
		) VALUES ($1,$2,$2,$3,$4,$5,$6,$7,$8,$9)
	`, intentID, operating, execution, action, pin.stop, shipment, shipmentTenant, cargo, intentStatus)
	if err != nil {
		t.Fatal(err)
	}
	if intentStatus == "pending" {
		return
	}
	_, err = env.pool.Exec(env.ctx, `
		INSERT INTO documents.pod_delivery_action_evidence (
			id, upload_intent_id, document_tenant_id, operating_tenant_id, execution_id,
			execution_action_id, execution_stop_id, shipment_id, shipment_tenant_id, cargo_id, document_id
		) VALUES ($1,$2,$3,$3,$4,$5,$6,$7,$8,$9,$10)
	`, uuid.New(), intentID, operating, execution, action, pin.stop, shipment, shipmentTenant, cargo, documentID)
	if err != nil {
		t.Fatal(err)
	}
}
