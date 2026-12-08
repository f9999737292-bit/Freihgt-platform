package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/freight-platform/shipment-service/internal/domain"
	"github.com/freight-platform/shipment-service/internal/podauthority"
)

// EnablePODProtectedFlow turns on the delivery completion guard.
// The authority is consulted on the open command transaction and must not perform an external HTTP call.
// A nil authority fails closed. The legacy command path stays unchanged until this is called.
func (r *TransportExecutionCommandRepository) EnablePODProtectedFlow(authority podauthority.EvidenceAuthority) {
	if r == nil {
		return
	}
	if authority == nil {
		authority = podauthority.UnavailableEvidenceAuthority{}
	}
	r.podFlow = true
	r.evidence = authority
}

func rejectDeliveryWithoutPOD(ctx context.Context, tx pgx.Tx, scope *commandScope, action actionRow, shipment *domain.Shipment) error {
	decision, err := loadLatestPODRequirement(ctx, tx, scope.operatingTenant, action.ID)
	if err != nil {
		return domain.ExecutionCommandError(domain.ReasonPODEvidenceUnavailable, false)
	}
	subject := podauthority.DeliverySubject{
		OperatingTenantID: scope.operatingTenant,
		ExecutionID:       scope.cmd.ExecutionID,
		ActiveRevisionID:  scope.revisionID,
		ActionID:          action.ID,
		StopID:            action.StopID,
		ShipmentID:        action.ShipmentID,
		ShipmentTenantID:  action.TenantID,
		CargoID:           action.CargoID,
		ShipmentStatus:    shipment.Status,
	}
	evidencePresent := false
	var evidenceErr error
	if decision.Found && decision.State == "KNOWN" && decision.PodRequired != nil && *decision.PodRequired && decision.DocumentType == "POD" {
		authority := scope.evidence
		if authority == nil {
			authority = podauthority.UnavailableEvidenceAuthority{}
		}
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
	return nil
}

func loadLatestPODRequirement(ctx context.Context, tx pgx.Tx, operatingTenantID, actionID uuid.UUID) (podauthority.RequirementFact, error) {
	var fact podauthority.RequirementFact
	var documentType *string
	err := tx.QueryRow(ctx, `
		SELECT execution_id, execution_revision_id, execution_stop_id, shipment_id, cargo_id,
			decision_state, pod_required, required_document_type
		FROM transport.transport_execution_pod_requirement_decisions
		WHERE operating_tenant_id = $1 AND execution_action_id = $2
		ORDER BY decision_version DESC
		LIMIT 1
	`, operatingTenantID, actionID).Scan(
		&fact.ExecutionID,
		&fact.RevisionID,
		&fact.StopID,
		&fact.ShipmentID,
		&fact.CargoID,
		&fact.State,
		&fact.PodRequired,
		&documentType,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return podauthority.RequirementFact{}, nil
	}
	if err != nil {
		return podauthority.RequirementFact{}, err
	}
	fact.Found = true
	if documentType != nil {
		fact.DocumentType = *documentType
	}
	return fact, nil
}
