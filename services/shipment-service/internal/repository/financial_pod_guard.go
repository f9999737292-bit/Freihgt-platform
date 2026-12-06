package repository

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/freight-platform/shipment-service/internal/domain"
	"github.com/freight-platform/shipment-service/internal/podauthority"
)

// EnablePODProtectedFlow turns on the financial status evidence guard.
// A nil authority fails closed. Status changes stay on the legacy path until this is called.
func (r *ShipmentRepository) EnablePODProtectedFlow(authority podauthority.EvidenceAuthority) {
	if r == nil {
		return
	}
	if authority == nil {
		authority = podauthority.UnavailableEvidenceAuthority{}
	}
	r.podFlow = true
	r.evidence = authority
}

type financialDeliveryAction struct {
	id        uuid.UUID
	stopID    uuid.UUID
	shipment  uuid.UUID
	tenant    uuid.UUID
	cargo     uuid.UUID
	execution uuid.UUID
}

func (r *ShipmentRepository) rejectFinancialStatusWithoutPOD(ctx context.Context, tx pgx.Tx, shipmentTenant, shipmentID uuid.UUID) error {
	var shipmentStatus string
	if err := tx.QueryRow(ctx, `
		SELECT status
		FROM transport.shipments
		WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
	`, shipmentID, shipmentTenant).Scan(&shipmentStatus); err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	actions, err := listFinancialDeliveryActions(ctx, tx, shipmentTenant, shipmentID)
	if err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	if len(actions) == 0 {
		return nil
	}
	locked, err := lockFinancialExecutions(ctx, tx, actions)
	if err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	actions, err = listFinancialDeliveryActions(ctx, tx, shipmentTenant, shipmentID)
	if err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	authority := r.evidence
	if authority == nil {
		authority = podauthority.UnavailableEvidenceAuthority{}
	}
	for _, action := range actions {
		held, ok := locked[action.execution]
		if !ok {
			return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
		}
		decision, err := loadLatestPODRequirement(ctx, tx, held.operating, action.id)
		if err != nil {
			return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
		}
		subject := podauthority.DeliverySubject{
			OperatingTenantID: held.operating,
			ExecutionID:       action.execution,
			ActiveRevisionID:  held.revision,
			ActionID:          action.id,
			StopID:            action.stopID,
			ShipmentID:        action.shipment,
			ShipmentTenantID:  action.tenant,
			CargoID:           action.cargo,
			ShipmentStatus:    shipmentStatus,
		}
		evidencePresent := false
		var evidenceErr error
		if decision.Found && decision.State == "KNOWN" && decision.PodRequired != nil && *decision.PodRequired && decision.DocumentType == "POD" {
			evidencePresent, evidenceErr = authority.CompletedEvidence(podauthority.ContextWithQuerier(ctx, tx), podauthority.EvidenceSubject{
				OperatingTenantID: subject.OperatingTenantID,
				ExecutionID:       subject.ExecutionID,
				ExecutionActionID: subject.ActionID,
				ShipmentID:        subject.ShipmentID,
				ShipmentTenantID:  subject.ShipmentTenantID,
				CargoID:           subject.CargoID,
			})
		}
		if reason := podauthority.CompletionDenial(decision, subject, evidencePresent, evidenceErr); reason != "" {
			return domain.ExecutionCommandError(reason, false)
		}
	}
	return nil
}

type lockedExecution struct {
	operating uuid.UUID
	revision  uuid.UUID
}

func lockFinancialExecutions(ctx context.Context, tx pgx.Tx, actions []financialDeliveryAction) (map[uuid.UUID]lockedExecution, error) {
	ids := make([]uuid.UUID, 0, len(actions))
	seen := map[uuid.UUID]struct{}{}
	for _, action := range actions {
		if _, ok := seen[action.execution]; ok {
			continue
		}
		seen[action.execution] = struct{}{}
		ids = append(ids, action.execution)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	locked := make(map[uuid.UUID]lockedExecution, len(ids))
	for _, id := range ids {
		var row lockedExecution
		var revision *uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT operating_tenant_id, current_revision_id
			FROM transport.transport_executions
			WHERE id = $1
			FOR UPDATE
		`, id).Scan(&row.operating, &revision)
		if err != nil {
			return nil, err
		}
		if revision == nil {
			return nil, errors.New("execution has no current revision")
		}
		row.revision = *revision
		locked[id] = row
	}
	return locked, nil
}

func listFinancialDeliveryActions(ctx context.Context, tx pgx.Tx, shipmentTenant, shipmentID uuid.UUID) ([]financialDeliveryAction, error) {
	rows, err := tx.Query(ctx, `
		SELECT action.id, action.execution_stop_id, action.shipment_id, action.shipment_tenant_id, action.cargo_id, execution.id
		FROM transport.transport_execution_actions AS action
		JOIN transport.transport_execution_stops AS stop
		  ON stop.id = action.execution_stop_id
		JOIN transport.transport_executions AS execution
		  ON execution.id = stop.execution_id
		JOIN transport.transport_execution_revisions AS revision
		  ON revision.id = execution.current_revision_id
		 AND revision.execution_id = execution.id
		 AND revision.status = 'ACTIVE'
		JOIN transport.transport_execution_revision_actions AS link
		  ON link.revision_id = revision.id
		 AND link.action_id = action.id
		 AND link.membership <> 'SUPERSEDED'
		WHERE action.shipment_id = $1
		  AND action.shipment_tenant_id = $2
		  AND action.action_type = 'DELIVERY'
		ORDER BY execution.id, action.id
	`, shipmentID, shipmentTenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financialDeliveryAction
	for rows.Next() {
		var action financialDeliveryAction
		if err := rows.Scan(&action.id, &action.stopID, &action.shipment, &action.tenant, &action.cargo, &action.execution); err != nil {
			return nil, err
		}
		out = append(out, action)
	}
	return out, rows.Err()
}
