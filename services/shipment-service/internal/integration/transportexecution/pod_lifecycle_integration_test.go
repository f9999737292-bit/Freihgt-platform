//go:build integration

package transportexecution

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/shipment-service/internal/domain"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/freight-platform/shipment-service/internal/repository"
	"github.com/freight-platform/shipment-service/internal/service"
)

const c1r1Schema = `
CREATE TABLE transport.transport_execution_pod_requirement_decisions (
    id uuid PRIMARY KEY,
    decision_version integer NOT NULL,
    operating_tenant_id uuid NOT NULL,
    execution_id uuid NOT NULL,
    execution_action_id uuid NOT NULL,
    execution_revision_id uuid NULL,
    execution_stop_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    cargo_id uuid NOT NULL,
    decision_state text NOT NULL,
    pod_required boolean NULL,
    required_document_type text NULL
);
CREATE SCHEMA IF NOT EXISTS contract;
CREATE TABLE contract.pod_delivery_action_evidence (
    id uuid PRIMARY KEY,
    operating_tenant_id uuid NOT NULL,
    document_tenant_id uuid NOT NULL,
    execution_id uuid NOT NULL,
    execution_action_id uuid NOT NULL,
    shipment_id uuid NOT NULL,
    shipment_tenant_id uuid NOT NULL,
    cargo_id uuid NOT NULL
);
`

type contractEvidence struct{}

func (contractEvidence) CompletedEvidence(ctx context.Context, subject podauthority.EvidenceSubject) (bool, error) {
	querier, ok := podauthority.QuerierFrom(ctx)
	if !ok {
		return false, podauthority.ErrUnavailable
	}
	var n int
	err := querier.QueryRow(ctx, `
		SELECT count(*)
		FROM contract.pod_delivery_action_evidence
		WHERE operating_tenant_id = $1
		  AND document_tenant_id = $1
		  AND execution_id = $2
		  AND execution_action_id = $3
		  AND shipment_id = $4
		  AND shipment_tenant_id = $5
		  AND cargo_id = $6
	`, subject.OperatingTenantID, subject.ExecutionID, subject.ExecutionActionID, subject.ShipmentID, subject.ShipmentTenantID, subject.CargoID).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func TestC1R1PODLifecycle(t *testing.T) {
	env := startPostgres(t)
	commandTestCtx = env.ctx
	if _, err := env.pool.Exec(env.ctx, c1r1Schema); err != nil {
		t.Fatal(err)
	}
	protected := guardedCommands(env, contractEvidence{})
	legacy := service.NewTransportExecutionCommandService(repository.NewTransportExecutionCommandRepository(env.pool))
	closed := guardedCommands(env, podauthority.UnavailableEvidenceAuthority{})
	when := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	t.Run("C1R1-001-006-014 mandatory binding", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when)
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		key := "c1r1-missing-" + fx.execution.String()
		denyDelivery(t, env, protected, fx, 2, 0, key, when.Add(20*time.Minute), domain.ReasonPODEvidenceRequired)
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, key)

		insertContractEvidence(t, env, pin, uuid.New(), pin.execution, pin.id, pin.cargo)
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-tenant-"+fx.execution.String(), when.Add(21*time.Minute), domain.ReasonPODEvidenceRequired)
		insertContractEvidence(t, env, pin, fx.operating, uuid.New(), pin.id, pin.cargo)
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-execution-"+fx.execution.String(), when.Add(22*time.Minute), domain.ReasonPODEvidenceRequired)
		insertContractEvidence(t, env, pin, fx.operating, pin.execution, uuid.New(), pin.cargo)
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-action-"+fx.execution.String(), when.Add(23*time.Minute), domain.ReasonPODEvidenceRequired)
		insertContractEvidence(t, env, pin, fx.operating, pin.execution, pin.id, uuid.New())
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-cargo-"+fx.execution.String(), when.Add(24*time.Minute), domain.ReasonPODEvidenceRequired)
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, "c1r1-cargo-"+fx.execution.String())

		insertContractEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.cargo)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "c1r1-valid-"+fx.execution.String(), when.Add(25*time.Minute))
		if res.ShipmentStatus != domain.ShipmentStatusDelivered || res.ActionStatus != domain.ActionStatusCompleted || res.EvidenceID == nil {
			t.Fatalf("valid evidence status=%s action=%s", res.ShipmentStatus, res.ActionStatus)
		}
		if evidenceState(t, env, *res.EvidenceID) != domain.CargoEvidenceUnloaded {
			t.Fatal("valid evidence did not finish through the existing delivery machine")
		}
		version := actionVersionOf(t, env, pin.id)
		second := confirmDelivery(t, env, protected, fx, 2, 0, "c1r1-repeat-"+fx.execution.String(), when.Add(26*time.Minute))
		if second.Replayed || second.EvidenceID == nil || *second.EvidenceID != *res.EvidenceID {
			t.Fatal("repeat confirm duplicated or dropped the original evidence")
		}
		if actionVersionOf(t, env, pin.id) != version {
			t.Fatal("repeat confirm changed the action version")
		}
		if evidenceCount(t, env, fx.ships[0].shipmentID, domain.CargoEvidenceUnloaded) != 1 {
			t.Fatal("repeat confirm wrote a second unloaded row")
		}
		if countWhere(t, env, "transport.shipment_status_history", "shipment_id=$1 AND to_status=$2", fx.ships[0].shipmentID, domain.ShipmentStatusDelivered) != 1 {
			t.Fatal("repeat confirm wrote a second delivered event")
		}
	})

	t.Run("C1R1-007-008 optional and unknown", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-absent-"+fx.execution.String(), when.Add(80*time.Minute), domain.ReasonPODRequirementUnknown)
		insertPODDecision(t, env, fx, pin, 1, "UNKNOWN", nil, "", nil)
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-unknown-"+fx.execution.String(), when.Add(81*time.Minute), domain.ReasonPODRequirementUnknown)
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, "c1r1-unknown-"+fx.execution.String())
		insertPODDecision(t, env, fx, pin, 2, "KNOWN", c1r1Bool(false), "", &fx.revision)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "c1r1-optional-"+fx.execution.String(), when.Add(82*time.Minute))
		if res.ShipmentStatus != domain.ShipmentStatusDelivered || res.ActionStatus != domain.ActionStatusCompleted {
			t.Fatalf("optional POD status=%s action=%s", res.ShipmentStatus, res.ActionStatus)
		}
	})

	t.Run("C1R1-009 unavailable evidence authority", func(t *testing.T) {
		fx := reachUnloading(t, env, closed, when.Add(2*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertContractEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.cargo)
		denyDelivery(t, env, closed, fx, 2, 0, "c1r1-unavailable-"+fx.execution.String(), when.Add(140*time.Minute), domain.ReasonPODEvidenceUnavailable)
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, "c1r1-unavailable-"+fx.execution.String())
	})

	t.Run("C1R1-011 concurrent confirm", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(3*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertContractEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.cargo)
		version := stopVersion(t, env, fx.stops[2])
		var wg sync.WaitGroup
		results := make([]domain.ExecutionCommandResult, 2)
		errs := make([]error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				results[i], errs[i] = protected.Execute(env.ctx, fx.driverCmd(domain.CommandConfirmDelivery, 2, 0, "c1r1-concurrent-"+fx.execution.String()+"-"+string(rune('a'+i)), when.Add(200*time.Minute), version, ""))
			}(i)
		}
		wg.Wait()
		if errs[0] != nil || errs[1] != nil {
			t.Fatalf("errs %v %v", errs[0], errs[1])
		}
		if results[0].EvidenceID == nil || results[1].EvidenceID == nil || *results[0].EvidenceID != *results[1].EvidenceID {
			t.Fatal("concurrent confirms diverged")
		}
		if evidenceCount(t, env, fx.ships[0].shipmentID, domain.CargoEvidenceUnloaded) != 1 {
			t.Fatal("concurrent confirms wrote two unloaded rows")
		}
		if actionVersionOf(t, env, pin.id) != pin.version+1 {
			t.Fatalf("action version %d", actionVersionOf(t, env, pin.id))
		}
	})

	t.Run("C1R1-012 multi-stop evidence is action specific", func(t *testing.T) {
		fx := deliveryRoute(t, env, protected, when.Add(4*time.Hour))
		c1r1ServiceStop(t, env, protected, fx, 2, "c1r1-ms2-"+fx.execution.String(), when.Add(250*time.Minute))
		first := actionPinOf(t, env, fx.actions[2][0])
		second := actionPinOf(t, env, fx.actions[3][0])
		insertPODDecision(t, env, fx, first, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertPODDecision(t, env, fx, second, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertContractEvidence(t, env, first, fx.operating, first.execution, first.id, first.cargo)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "c1r1-ms-first-"+fx.execution.String(), when.Add(253*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted || res.ShipmentStatus == domain.ShipmentStatusDelivered {
			t.Fatalf("first stop action=%s shipment=%s", res.ActionStatus, res.ShipmentStatus)
		}
		mustExec(t, protected, fx.driverCmd(domain.CommandCompleteStop, 2, -1, "c1r1-ms-complete-"+fx.execution.String(), when.Add(254*time.Minute), stopVersion(t, env, fx.stops[2]), ""))
		c1r1ServiceStop(t, env, protected, fx, 3, "c1r1-ms3-"+fx.execution.String(), when.Add(255*time.Minute))
		denyDelivery(t, env, protected, fx, 3, 0, "c1r1-ms-second-"+fx.execution.String(), when.Add(258*time.Minute), domain.ReasonPODEvidenceRequired)
		if actionStatusOf(t, env, second.id) != domain.ActionStatusPending || shipmentStatus(t, env, fx.ships[0].shipmentID, fx.ships[0].tenantID) == domain.ShipmentStatusDelivered {
			t.Fatal("second stop was completed by the first stop evidence")
		}
		insertContractEvidence(t, env, second, fx.operating, second.execution, second.id, second.cargo)
		res = confirmDelivery(t, env, protected, fx, 3, 0, "c1r1-ms-second-ok-"+fx.execution.String(), when.Add(259*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted || res.ShipmentStatus != domain.ShipmentStatusDelivered {
			t.Fatalf("second stop action=%s shipment=%s", res.ActionStatus, res.ShipmentStatus)
		}
	})

	t.Run("C1R1-013 multi-cargo binding", func(t *testing.T) {
		fx := reachTwoCargoUnloading(t, env, protected, when.Add(5*time.Hour))
		first := actionPinOf(t, env, fx.actions[2][0])
		second := actionPinOf(t, env, fx.actions[2][1])
		insertPODDecision(t, env, fx, first, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertPODDecision(t, env, fx, second, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertContractEvidence(t, env, first, fx.operating, first.execution, first.id, first.cargo)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "c1r1-cargo-a-"+fx.execution.String(), when.Add(330*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted || shipmentStatus(t, env, fx.ships[0].shipmentID, fx.ships[0].tenantID) != domain.ShipmentStatusDelivered {
			t.Fatal("matching cargo did not complete its own delivery")
		}
		denyDelivery(t, env, protected, fx, 2, 1, "c1r1-cargo-b-"+fx.execution.String(), when.Add(331*time.Minute), domain.ReasonPODEvidenceRequired)
		if actionStatusOf(t, env, second.id) != domain.ActionStatusPending || shipmentStatus(t, env, fx.ships[1].shipmentID, fx.ships[1].tenantID) == domain.ShipmentStatusDelivered {
			t.Fatal("cargo A evidence completed cargo B")
		}
	})

	t.Run("C1R1-015 pickup unaffected", func(t *testing.T) {
		fx := prepareService(t, env, protected, when.Add(6*time.Hour), []string{domain.ShipmentStatusPickupSlotBooked}, [][]actionSpec{{{0, domain.ActionTypePickup}}})
		pin := actionPinOf(t, env, fx.actions[1][0])
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		res := mustExec(t, protected, fx.driverCmd(domain.CommandConfirmPickup, 1, 0, "c1r1-pickup-"+fx.execution.String(), when.Add(370*time.Minute), stopVersion(t, env, fx.stops[1]), ""))
		if res.ActionStatus != domain.ActionStatusCompleted || res.EvidenceID == nil || evidenceState(t, env, *res.EvidenceID) != domain.CargoEvidenceConfirmedOnboard {
			t.Fatal("pickup was blocked by the delivery guard")
		}
	})

	t.Run("C1R1-016 revision and cancellation", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(7*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		stale := fx.driverCmd(domain.CommandConfirmDelivery, 2, 0, "c1r1-stale-"+fx.execution.String(), when.Add(430*time.Minute), stopVersion(t, env, fx.stops[2]), "")
		stale.RevisionID = uuid.New()
		if _, err := protected.Execute(env.ctx, stale); reason(err) != domain.ReasonStaleRevision {
			t.Fatalf("inactive revision reason %s", reason(err))
		}
		assertNoDeliveryMutation(t, env, fx.ships[0], pin, stale.IdempotencyKey)
		other := uuid.New()
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &other)
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-revision-"+fx.execution.String(), when.Add(431*time.Minute), domain.ReasonPODRevisionMismatch)
		if _, err := env.pool.Exec(env.ctx, `UPDATE transport.shipments SET status = 'CANCELLED' WHERE id = $1`, fx.ships[0].shipmentID); err != nil {
			t.Fatal(err)
		}
		insertPODDecision(t, env, fx, pin, 2, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		denyDelivery(t, env, protected, fx, 2, 0, "c1r1-cancelled-"+fx.execution.String(), when.Add(432*time.Minute), domain.ReasonPODShipmentCancelled)
		if actionStatusOf(t, env, pin.id) != domain.ActionStatusPending {
			t.Fatal("cancelled shipment completed the delivery")
		}
	})

	t.Run("C1R1-018 legacy confirm unchanged", func(t *testing.T) {
		fx := reachUnloading(t, env, legacy, when.Add(8*time.Hour))
		res := mustExec(t, legacy, fx.driverCmd(domain.CommandConfirmDelivery, 2, 0, "c1r1-legacy-"+fx.execution.String(), when.Add(490*time.Minute), stopVersion(t, env, fx.stops[2]), ""))
		if res.ShipmentStatus != domain.ShipmentStatusDelivered || res.ActionStatus != domain.ActionStatusCompleted {
			t.Fatalf("legacy status=%s action=%s", res.ShipmentStatus, res.ActionStatus)
		}
	})

	t.Run("C1R1-019 transaction resources released", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(9*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		for i := 0; i < 20; i++ {
			denyDelivery(t, env, protected, fx, 2, 0, "c1r1-pool-"+fx.execution.String()+"-"+uuid.NewString(), when.Add(time.Duration(540+i)*time.Minute), domain.ReasonPODRequirementUnknown)
		}
		if got := env.pool.Stat().AcquiredConns(); got != 0 {
			t.Fatalf("acquired connections %d", got)
		}
		var one int
		if err := env.pool.QueryRow(env.ctx, `SELECT 1`).Scan(&one); err != nil || one != 1 {
			t.Fatalf("pool query after denials: %v", err)
		}
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(false), "", &fx.revision)
		res := confirmDelivery(t, env, protected, fx, 2, 0, "c1r1-pool-ok-"+fx.execution.String(), when.Add(570*time.Minute))
		if res.ActionStatus != domain.ActionStatusCompleted {
			t.Fatalf("later confirm action=%s", res.ActionStatus)
		}
		if env.pool.Stat().AcquiredConns() != 0 {
			t.Fatalf("acquired connections after success %d", env.pool.Stat().AcquiredConns())
		}
	})
}

type actionPin struct {
	id        uuid.UUID
	execution uuid.UUID
	stop      uuid.UUID
	shipment  uuid.UUID
	tenant    uuid.UUID
	cargo     uuid.UUID
	version   int
}

func guardedCommands(env *execEnv, authority podauthority.EvidenceAuthority) *service.TransportExecutionCommandService {
	repo := repository.NewTransportExecutionCommandRepository(env.pool)
	repo.EnablePODProtectedFlow(authority)
	return service.NewTransportExecutionCommandService(repo)
}

func actionPinOf(t *testing.T, env *execEnv, actionID uuid.UUID) actionPin {
	t.Helper()
	var pin actionPin
	pin.id = actionID
	err := env.pool.QueryRow(env.ctx, `
		SELECT stop.execution_id, action.execution_stop_id, action.shipment_id, action.shipment_tenant_id, action.cargo_id, action.version
		FROM transport.transport_execution_actions AS action
		JOIN transport.transport_execution_stops AS stop ON stop.id = action.execution_stop_id
		WHERE action.id = $1
	`, actionID).Scan(&pin.execution, &pin.stop, &pin.shipment, &pin.tenant, &pin.cargo, &pin.version)
	if err != nil {
		t.Fatal(err)
	}
	return pin
}

func actionVersionOf(t *testing.T, env *execEnv, actionID uuid.UUID) int {
	t.Helper()
	var version int
	if err := env.pool.QueryRow(env.ctx, `SELECT version FROM transport.transport_execution_actions WHERE id = $1`, actionID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func insertPODDecision(t *testing.T, env *execEnv, fx execFixture, pin actionPin, version int, state string, required *bool, documentType string, revisionID *uuid.UUID) {
	t.Helper()
	var document *string
	if documentType != "" {
		document = &documentType
	}
	_, err := env.pool.Exec(env.ctx, `
		INSERT INTO transport.transport_execution_pod_requirement_decisions (
			id, decision_version, operating_tenant_id, execution_id, execution_action_id,
			execution_revision_id, execution_stop_id, shipment_id, cargo_id,
			decision_state, pod_required, required_document_type
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, uuid.New(), version, fx.operating, pin.execution, pin.id, revisionID, pin.stop, pin.shipment, pin.cargo, state, required, document)
	if err != nil {
		t.Fatal(err)
	}
}

func insertContractEvidence(t *testing.T, env *execEnv, pin actionPin, operating, execution, action, cargo uuid.UUID) {
	t.Helper()
	_, err := env.pool.Exec(env.ctx, `
		INSERT INTO contract.pod_delivery_action_evidence (
			id, operating_tenant_id, document_tenant_id, execution_id, execution_action_id,
			shipment_id, shipment_tenant_id, cargo_id
		) VALUES ($1,$2,$2,$3,$4,$5,$6,$7)
	`, uuid.New(), operating, execution, action, pin.shipment, pin.tenant, cargo)
	if err != nil {
		t.Fatal(err)
	}
}

func denyDelivery(t *testing.T, env *execEnv, commands *service.TransportExecutionCommandService, fx execFixture, stopIndex, actionIndex int, key string, occurred time.Time, want string) {
	t.Helper()
	_, err := commands.Execute(env.ctx, fx.driverCmd(domain.CommandConfirmDelivery, stopIndex, actionIndex, key, occurred, stopVersion(t, env, fx.stops[stopIndex]), ""))
	if reason(err) != want {
		t.Fatalf("reason %s, want %s, err %v", reason(err), want, err)
	}
}

func confirmDelivery(t *testing.T, env *execEnv, commands *service.TransportExecutionCommandService, fx execFixture, stopIndex, actionIndex int, key string, occurred time.Time) domain.ExecutionCommandResult {
	t.Helper()
	res, err := commands.Execute(env.ctx, fx.driverCmd(domain.CommandConfirmDelivery, stopIndex, actionIndex, key, occurred, stopVersion(t, env, fx.stops[stopIndex]), ""))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func assertNoDeliveryMutation(t *testing.T, env *execEnv, ship seededShipment, pin actionPin, key string) {
	t.Helper()
	if actionStatusOf(t, env, pin.id) != domain.ActionStatusPending {
		t.Fatal("delivery action left PENDING")
	}
	if actionVersionOf(t, env, pin.id) != pin.version {
		t.Fatal("denied confirm changed the action version")
	}
	if evidenceCount(t, env, ship.shipmentID, domain.CargoEvidenceUnloaded) != 0 {
		t.Fatal("denied confirm wrote unloaded cargo evidence")
	}
	if countWhere(t, env, "transport.shipment_status_history", "shipment_id=$1 AND to_status=$2", ship.shipmentID, domain.ShipmentStatusDelivered) != 0 {
		t.Fatal("denied confirm wrote a delivered status event")
	}
	if shipmentStatus(t, env, ship.shipmentID, ship.tenantID) == domain.ShipmentStatusDelivered {
		t.Fatal("denied confirm moved the shipment to DELIVERED")
	}
	if countWhere(t, env, "transport.transport_execution_commands", "idempotency_key=$1", key) != 0 {
		t.Fatal("denied confirm left a command row")
	}
}

func c1r1ServiceStop(t *testing.T, env *execEnv, commands *service.TransportExecutionCommandService, fx execFixture, stopIndex int, key string, occurred time.Time) {
	t.Helper()
	mustExec(t, commands, fx.driverCmd(domain.CommandArriveStop, stopIndex, -1, key+"-arrive", occurred, stopVersion(t, env, fx.stops[stopIndex]), ""))
	mustExec(t, commands, fx.driverCmd(domain.CommandStartStopService, stopIndex, -1, key+"-start", occurred.Add(time.Minute), stopVersion(t, env, fx.stops[stopIndex]), ""))
}

func reachTwoCargoUnloading(t *testing.T, env *execEnv, commands *service.TransportExecutionCommandService, when time.Time) execFixture {
	t.Helper()
	fx := newFixture(t, env, []string{domain.ShipmentStatusPickupSlotBooked, domain.ShipmentStatusPickupSlotBooked}, [][]actionSpec{
		{{0, domain.ActionTypePickup}, {1, domain.ActionTypePickup}},
		{{0, domain.ActionTypeDelivery}, {1, domain.ActionTypeDelivery}},
	})
	id := fx.execution.String()
	skipStart(t, env, commands, fx, when)
	c1r1ServiceStop(t, env, commands, fx, 1, "c1r1-mc-pick-"+id, when.Add(3*time.Minute))
	mustExec(t, commands, fx.driverCmd(domain.CommandConfirmPickup, 1, 0, "c1r1-mc-confirm-0-"+id, when.Add(6*time.Minute), stopVersion(t, env, fx.stops[1]), ""))
	mustExec(t, commands, fx.driverCmd(domain.CommandConfirmPickup, 1, 1, "c1r1-mc-confirm-1-"+id, when.Add(7*time.Minute), stopVersion(t, env, fx.stops[1]), ""))
	mustExec(t, commands, fx.driverCmd(domain.CommandCompleteStop, 1, -1, "c1r1-mc-complete-"+id, when.Add(8*time.Minute), stopVersion(t, env, fx.stops[1]), ""))
	for i := 0; i < 2; i++ {
		depart := fx.driverCmd(domain.CommandDepartedPickup, -1, -1, "c1r1-mc-depart-"+id+"-"+string(rune('a'+i)), when.Add(time.Duration(9+i)*time.Minute), 1, "")
		depart.ShipmentID = fx.ships[i].shipmentID
		depart.ShipmentTenantID = fx.ships[i].tenantID
		mustExec(t, commands, depart)
	}
	c1r1ServiceStop(t, env, commands, fx, 2, "c1r1-mc-drop-"+id, when.Add(12*time.Minute))
	return fx
}

func c1r1Bool(value bool) *bool {
	return &value
}
