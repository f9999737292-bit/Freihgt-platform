//go:build integration

package transportexecution

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/shipment-service/internal/domain"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/freight-platform/shipment-service/internal/repository"
	"github.com/freight-platform/shipment-service/internal/service"
)

func runA2CR2FinancialBinding(t *testing.T, env *execEnv, protected, legacy *service.TransportExecutionCommandService, when time.Time) {
	t.Helper()
	financial := newFinancialService(env, podauthority.CommandEvidenceAuthority{})
	transition := domain.NewUserTransitionContext(uuid.New(), nil, when.Add(30*time.Hour))

	t.Run("R2-001", func(t *testing.T) {
		ship := seedShipment(t, env, "r2-unbound", domain.ShipmentStatusDeliveryConfirmed)
		row := reloadShipment(t, env, ship)
		done, err := financial.UpdateStatus(env.ctx, row.TenantID, row.ID, domain.UpdateShipmentStatusInput{Status: domain.ShipmentStatusDocumentsCompleted}, transition)
		if err != nil || done.Status != domain.ShipmentStatusDocumentsCompleted {
			t.Fatalf("unbound legacy transition err=%v", err)
		}
	})

	t.Run("R2-002", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(31*time.Hour))
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		if _, err := env.pool.Exec(env.ctx, `UPDATE transport.transport_execution_revisions SET status = 'SUPERSEDED' WHERE id = $1`, fx.revision); err != nil {
			t.Fatal(err)
		}
		denyFinancialStatus(t, env, financial, fx.ships[0], transition, domain.ReasonPODRevisionMismatch)
	})

	t.Run("R2-003", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(32*time.Hour))
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		if countWhere(t, env, "transport.transport_execution_participants", "shipment_id=$1", fx.ships[0].shipmentID) == 0 {
			t.Fatal("execution-bound fixture has no participant row")
		}
		if _, err := env.pool.Exec(env.ctx, `
			DELETE FROM transport.transport_execution_revision_actions
			WHERE revision_id = $1 AND action_id IN (
				SELECT id FROM transport.transport_execution_actions
				WHERE shipment_id = $2 AND action_type = 'DELIVERY'
			)
		`, fx.revision, fx.ships[0].shipmentID); err != nil {
			t.Fatal(err)
		}
		denyFinancialStatus(t, env, financial, fx.ships[0], transition, domain.ReasonPODRequirementUnknown)
	})

	t.Run("R2-004", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(33*time.Hour))
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		if _, err := env.pool.Exec(env.ctx, `
			UPDATE transport.transport_execution_revision_actions
			SET membership = 'SUPERSEDED'
			WHERE revision_id = $1 AND action_id IN (
				SELECT id FROM transport.transport_execution_actions
				WHERE shipment_id = $2 AND action_type = 'DELIVERY'
			)
		`, fx.revision, fx.ships[0].shipmentID); err != nil {
			t.Fatal(err)
		}
		denyFinancialStatus(t, env, financial, fx.ships[0], transition, domain.ReasonPODRequirementUnknown)
	})

	t.Run("R2-005", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(34*time.Hour))
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		if _, err := env.pool.Exec(env.ctx, `
			DELETE FROM transport.transport_execution_participants
			WHERE shipment_tenant_id = $1 AND shipment_id = $2
		`, fx.ships[0].tenantID, fx.ships[0].shipmentID); err != nil {
			t.Fatal(err)
		}
		denyFinancialStatus(t, env, financial, fx.ships[0], transition, domain.ReasonPODRequirementUnknown)
	})

	t.Run("R2-006", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(35*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		denyFinancialWhileExecutionLocked(t, env, financial, fx, transition, func() error {
			_, err := env.pool.Exec(env.ctx, `
				UPDATE transport.transport_execution_revision_actions
				SET membership = 'SUPERSEDED'
				WHERE revision_id = $1 AND action_id = $2
			`, fx.revision, pin.id)
			return err
		})
	})

	t.Run("R2-007", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(36*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(true), "POD", &fx.revision)
		insertA2CEvidence(t, env, pin, fx.operating, pin.execution, pin.id, pin.shipment, pin.tenant, pin.cargo, "completed", false)
		row := reloadShipment(t, env, fx.ships[0])
		done, err := financial.UpdateStatus(env.ctx, row.TenantID, row.ID, domain.UpdateShipmentStatusInput{Status: domain.ShipmentStatusDocumentsCompleted}, transition)
		if err != nil || done.Status != domain.ShipmentStatusDocumentsCompleted {
			t.Fatalf("valid evidence err=%v", err)
		}
	})

	t.Run("R2-008", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(37*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		insertPODDecision(t, env, fx, pin, 1, "KNOWN", c1r1Bool(false), "", &fx.revision)
		row := reloadShipment(t, env, fx.ships[0])
		done, err := financial.UpdateStatus(env.ctx, row.TenantID, row.ID, domain.UpdateShipmentStatusInput{Status: domain.ShipmentStatusDocumentsCompleted}, transition)
		if err != nil || done.Status != domain.ShipmentStatusDocumentsCompleted {
			t.Fatalf("optional decision err=%v", err)
		}
	})

	t.Run("R2-009", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(38*time.Hour))
		pin := actionPinOf(t, env, fx.actions[2][0])
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		insertPODDecision(t, env, fx, pin, 1, "UNKNOWN", nil, "", nil)
		denyFinancialStatus(t, env, financial, fx.ships[0], transition, domain.ReasonPODRequirementUnknown)
	})

	t.Run("R2-011", func(t *testing.T) {
		fx := reachUnloading(t, env, protected, when.Add(39*time.Hour))
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		denyFinancialWhileExecutionLocked(t, env, financial, fx, transition, func() error {
			_, err := env.pool.Exec(env.ctx, `UPDATE transport.transport_execution_revisions SET status = 'SUPERSEDED' WHERE id = $1`, fx.revision)
			return err
		})
	})

	t.Run("R2-012", func(t *testing.T) {
		fx := reachUnloading(t, env, legacy, when.Add(40*time.Hour))
		_ = legacy
		setShipmentStatus(t, env, fx.ships[0], domain.ShipmentStatusDeliveryConfirmed)
		legacySvc := service.NewShipmentService(repository.NewShipmentRepository(env.pool), repository.NewDriverRepository(env.pool), repository.NewVehicleRepository(env.pool))
		row := reloadShipment(t, env, fx.ships[0])
		done, err := legacySvc.UpdateStatus(env.ctx, row.TenantID, row.ID, domain.UpdateShipmentStatusInput{Status: domain.ShipmentStatusDocumentsCompleted}, transition)
		if err != nil || done.Status != domain.ShipmentStatusDocumentsCompleted {
			t.Fatalf("disabled protected runtime err=%v", err)
		}
	})
}

func denyFinancialStatus(t *testing.T, env *execEnv, financial *service.ShipmentService, ship seededShipment, transition domain.StatusTransitionContext, want string) {
	t.Helper()
	row := reloadShipment(t, env, ship)
	beforeHistory := countWhere(t, env, "transport.shipment_status_history", "shipment_id=$1", row.ID)
	beforeOutbox := countWhere(t, env, "transport.shipment_event_outbox", "aggregate_id=$1", row.ID)
	_, err := financial.UpdateStatus(env.ctx, row.TenantID, row.ID, domain.UpdateShipmentStatusInput{Status: domain.ShipmentStatusDocumentsCompleted}, transition)
	if reason(err) != want {
		t.Fatalf("reason=%s want %s err=%v", reason(err), want, err)
	}
	if shipmentStatus(t, env, row.ID, row.TenantID) != domain.ShipmentStatusDeliveryConfirmed {
		t.Fatal("denied financial transition changed the shipment")
	}
	if countWhere(t, env, "transport.shipment_status_history", "shipment_id=$1", row.ID) != beforeHistory {
		t.Fatal("denied financial transition wrote status history")
	}
	if countWhere(t, env, "transport.shipment_event_outbox", "aggregate_id=$1", row.ID) != beforeOutbox {
		t.Fatal("denied financial transition wrote an outbox row")
	}
}

func denyFinancialWhileExecutionLocked(t *testing.T, env *execEnv, financial *service.ShipmentService, fx execFixture, transition domain.StatusTransitionContext, change func() error) {
	t.Helper()
	hold, err := env.pool.Begin(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(env.ctx) }()
	if _, err := hold.Exec(env.ctx, `SELECT id FROM transport.transport_executions WHERE id = $1 FOR UPDATE`, fx.execution); err != nil {
		t.Fatal(err)
	}
	row := reloadShipment(t, env, fx.ships[0])
	beforeHistory := countWhere(t, env, "transport.shipment_status_history", "shipment_id=$1", row.ID)
	beforeOutbox := countWhere(t, env, "transport.shipment_event_outbox", "aggregate_id=$1", row.ID)
	ctx, cancel := context.WithTimeout(env.ctx, 20*time.Second)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		_, updateErr := financial.UpdateStatus(ctx, row.TenantID, row.ID, domain.UpdateShipmentStatusInput{Status: domain.ShipmentStatusDocumentsCompleted}, transition)
		errCh <- updateErr
	}()
	time.Sleep(2 * time.Second)
	if _, err := hold.Exec(env.ctx, `SET LOCAL lock_timeout = '3s'`); err != nil {
		t.Fatal(err)
	}
	if err := change(); err != nil {
		t.Fatal(err)
	}
	if err := hold.Commit(env.ctx); err != nil {
		t.Fatal(err)
	}
	updateErr := <-errCh
	if reason(updateErr) != domain.ReasonPODEvidenceUnavailable && reason(updateErr) != domain.ReasonPODRequirementUnknown && reason(updateErr) != domain.ReasonPODRevisionMismatch {
		t.Fatalf("concurrent change reason=%s err=%v", reason(updateErr), updateErr)
	}
	if shipmentStatus(t, env, row.ID, row.TenantID) != domain.ShipmentStatusDeliveryConfirmed {
		t.Fatal("concurrent financial transition changed the shipment")
	}
	if countWhere(t, env, "transport.shipment_status_history", "shipment_id=$1", row.ID) != beforeHistory {
		t.Fatal("concurrent financial transition wrote status history")
	}
	if countWhere(t, env, "transport.shipment_event_outbox", "aggregate_id=$1", row.ID) != beforeOutbox {
		t.Fatal("concurrent financial transition wrote an outbox row")
	}
}
