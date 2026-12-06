package repository

import (
	"context"
	"sort"
	"strings"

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

type financialBinding struct {
	unbound        bool
	inconsistent   bool
	executions     []uuid.UUID
	operating      uuid.UUID
	hasRevision    bool
	revisionActive bool
	revision       uuid.UUID
	cargos         []uuid.UUID
	actions        []financialDeliveryAction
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
	before, err := loadFinancialBinding(ctx, tx, shipmentTenant, shipmentID)
	if err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	if before.unbound {
		after, err := loadFinancialBinding(ctx, tx, shipmentTenant, shipmentID)
		if err != nil || before.key() != after.key() || !after.unbound {
			return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
		}
		return nil
	}
	locked, err := lockFinancialExecutions(ctx, tx, before.executions)
	if err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	after, err := loadFinancialBinding(ctx, tx, shipmentTenant, shipmentID)
	if err != nil || before.key() != after.key() {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	if reason := after.denyReason(); reason != "" {
		return domain.ExecutionCommandError(reason, false)
	}
	held, ok := locked[after.executions[0]]
	if !ok || held.operating != after.operating || held.revision != after.revision {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	authority := r.evidence
	if authority == nil {
		authority = podauthority.UnavailableEvidenceAuthority{}
	}
	for _, action := range after.actions {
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

func (b financialBinding) denyReason() string {
	if b.unbound {
		return ""
	}
	if b.inconsistent {
		return domain.ReasonPODRequirementUnknown
	}
	if !b.hasRevision || !b.revisionActive {
		return domain.ReasonPODRevisionMismatch
	}
	if len(b.actions) == 0 || !b.cargosCovered() {
		return domain.ReasonPODRequirementUnknown
	}
	return ""
}

func (b financialBinding) cargosCovered() bool {
	covered := map[uuid.UUID]struct{}{}
	for _, action := range b.actions {
		if action.execution != b.executions[0] {
			return false
		}
		covered[action.cargo] = struct{}{}
	}
	if len(covered) != len(b.cargos) {
		return false
	}
	for _, cargo := range b.cargos {
		if _, ok := covered[cargo]; !ok {
			return false
		}
	}
	return true
}

func (b financialBinding) key() string {
	parts := []string{
		boolKey(b.unbound),
		boolKey(b.inconsistent),
		boolKey(b.hasRevision),
		boolKey(b.revisionActive),
		b.revision.String(),
		b.operating.String(),
	}
	for _, id := range b.executions {
		parts = append(parts, "e:"+id.String())
	}
	for _, id := range b.cargos {
		parts = append(parts, "c:"+id.String())
	}
	for _, action := range b.actions {
		parts = append(parts, "a:"+action.id.String())
	}
	return strings.Join(parts, "|")
}

func boolKey(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

type lockedExecution struct {
	operating uuid.UUID
	revision  uuid.UUID
}

func lockFinancialExecutions(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID]lockedExecution, error) {
	sorted := append([]uuid.UUID(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].String() < sorted[j].String() })
	locked := make(map[uuid.UUID]lockedExecution, len(sorted))
	for _, id := range sorted {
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
		if revision != nil {
			row.revision = *revision
		}
		locked[id] = row
	}
	return locked, nil
}

func loadFinancialBinding(ctx context.Context, tx pgx.Tx, shipmentTenant, shipmentID uuid.UUID) (financialBinding, error) {
	var binding financialBinding
	slot, slotFound, err := loadActiveExecutionSlot(ctx, tx, shipmentTenant, shipmentID)
	if err != nil {
		return binding, err
	}
	participants, err := loadFinancialParticipants(ctx, tx, shipmentTenant, shipmentID)
	if err != nil {
		return binding, err
	}
	if !slotFound && len(participants) == 0 {
		binding.unbound = true
		return binding, nil
	}
	executions := map[uuid.UUID]struct{}{}
	cargos := map[uuid.UUID]struct{}{}
	if slotFound {
		executions[slot] = struct{}{}
	}
	for _, row := range participants {
		executions[row.execution] = struct{}{}
		cargos[row.cargo] = struct{}{}
	}
	binding.executions = sortedUUIDs(executions)
	binding.cargos = sortedUUIDs(cargos)
	if len(binding.executions) != 1 || !slotFound || len(participants) == 0 || participants[0].execution != slot {
		binding.inconsistent = true
		return binding, nil
	}
	for _, row := range participants {
		if row.execution != slot {
			binding.inconsistent = true
			return binding, nil
		}
	}
	var revision *uuid.UUID
	if err := tx.QueryRow(ctx, `
		SELECT operating_tenant_id, current_revision_id
		FROM transport.transport_executions
		WHERE id = $1
	`, slot).Scan(&binding.operating, &revision); err != nil {
		return binding, err
	}
	if revision == nil {
		return binding, nil
	}
	var status string
	if err := tx.QueryRow(ctx, `
		SELECT status
		FROM transport.transport_execution_revisions
		WHERE id = $1 AND execution_id = $2 AND operating_tenant_id = $3
	`, *revision, slot, binding.operating).Scan(&status); err != nil {
		return binding, err
	}
	binding.hasRevision = true
	binding.revision = *revision
	binding.revisionActive = status == domain.RevisionStatusActive
	if !binding.revisionActive {
		return binding, nil
	}
	actions, err := listFinancialDeliveryActions(ctx, tx, shipmentTenant, shipmentID)
	if err != nil {
		return binding, err
	}
	for _, action := range actions {
		if action.execution != slot || action.shipment != shipmentID || action.tenant != shipmentTenant {
			binding.inconsistent = true
			return binding, nil
		}
	}
	sort.Slice(actions, func(i, j int) bool { return actions[i].id.String() < actions[j].id.String() })
	binding.actions = actions
	return binding, nil
}

type financialParticipant struct {
	execution uuid.UUID
	cargo     uuid.UUID
}

func loadActiveExecutionSlot(ctx context.Context, tx pgx.Tx, shipmentTenant, shipmentID uuid.UUID) (uuid.UUID, bool, error) {
	var execution uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT execution_id
		FROM transport.transport_execution_active_shipments
		WHERE shipment_tenant_id = $1 AND shipment_id = $2
	`, shipmentTenant, shipmentID).Scan(&execution)
	if err != nil {
		if err == pgx.ErrNoRows {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, err
	}
	return execution, true, nil
}

func loadFinancialParticipants(ctx context.Context, tx pgx.Tx, shipmentTenant, shipmentID uuid.UUID) ([]financialParticipant, error) {
	rows, err := tx.Query(ctx, `
		SELECT execution_id, cargo_id
		FROM transport.transport_execution_participants
		WHERE shipment_tenant_id = $1 AND shipment_id = $2
		ORDER BY execution_id, cargo_id
	`, shipmentTenant, shipmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financialParticipant
	for rows.Next() {
		var row financialParticipant
		if err := rows.Scan(&row.execution, &row.cargo); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func sortedUUIDs(values map[uuid.UUID]struct{}) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(values))
	for id := range values {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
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
