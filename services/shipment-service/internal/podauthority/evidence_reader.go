package podauthority

import (
	"context"

	"github.com/google/uuid"
)

// CommandEvidenceQuery is the only statement the delivery guard may run for evidence.
// It calls the Controller-owned function on the open command transaction.
// It does not read document bodies and it does not open another connection or an HTTP call.
const CommandEvidenceQuery = `SELECT transport.pod_completed_delivery_evidence_exists($1, $2, $3, $4, $5, $6)`

// EvidenceFunctionSQL is the proposed same-database authority function.
// It is not a migration. Controller assigns the migration number and applies it.
// The function returns only a boolean. shipment_runtime receives EXECUTE, not SELECT on documents.pod_delivery_action_evidence.
const EvidenceFunctionSQL = `
CREATE OR REPLACE FUNCTION transport.pod_completed_delivery_evidence_exists(
    p_operating_tenant_id uuid,
    p_execution_id uuid,
    p_execution_action_id uuid,
    p_shipment_id uuid,
    p_shipment_tenant_id uuid,
    p_cargo_id uuid
) RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM transport.transport_execution_actions AS action
        JOIN transport.transport_execution_stops AS stop
          ON stop.id = action.execution_stop_id
        JOIN transport.transport_executions AS execution
          ON execution.id = stop.execution_id
         AND execution.id = p_execution_id
         AND execution.operating_tenant_id = p_operating_tenant_id
        JOIN transport.transport_execution_revisions AS revision
          ON revision.id = execution.current_revision_id
         AND revision.execution_id = execution.id
         AND revision.operating_tenant_id = execution.operating_tenant_id
         AND revision.status = 'ACTIVE'
        JOIN transport.transport_execution_revision_actions AS link
          ON link.revision_id = revision.id
         AND link.action_id = action.id
         AND link.membership <> 'SUPERSEDED'
        JOIN documents.pod_delivery_action_evidence AS evidence
          ON evidence.operating_tenant_id = p_operating_tenant_id
         AND evidence.document_tenant_id = p_operating_tenant_id
         AND evidence.execution_id = p_execution_id
         AND evidence.execution_action_id = action.id
         AND evidence.execution_stop_id = action.execution_stop_id
         AND evidence.shipment_id = p_shipment_id
         AND evidence.shipment_tenant_id = p_shipment_tenant_id
         AND evidence.cargo_id = p_cargo_id
        JOIN documents.pod_delivery_action_upload_intent AS intent
          ON intent.id = evidence.upload_intent_id
         AND intent.status = 'completed'
         AND intent.document_tenant_id = evidence.document_tenant_id
         AND intent.operating_tenant_id = evidence.operating_tenant_id
         AND intent.execution_id = evidence.execution_id
         AND intent.execution_action_id = evidence.execution_action_id
         AND intent.execution_stop_id = evidence.execution_stop_id
         AND intent.shipment_id = evidence.shipment_id
         AND intent.shipment_tenant_id = evidence.shipment_tenant_id
         AND intent.cargo_id = evidence.cargo_id
        JOIN documents.documents AS document
          ON document.id = evidence.document_id
         AND document.deleted_at IS NULL
        WHERE action.id = p_execution_action_id
          AND action.shipment_id = p_shipment_id
          AND action.shipment_tenant_id = p_shipment_tenant_id
          AND action.cargo_id = p_cargo_id
          AND action.action_type = 'DELIVERY'
    );
$$;
`

// EvidenceFunctionPrivilegeSQL revokes public execution and grants only shipment_runtime.
// It does not grant SELECT, INSERT, UPDATE, or DELETE on documents.pod_delivery_action_evidence.
const EvidenceFunctionPrivilegeSQL = `
REVOKE ALL ON FUNCTION transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid) TO shipment_runtime;
`

// CommandEvidenceAuthority reads completed POD evidence through the command transaction.
// A missing querier, a missing function, or a privilege error fails closed.
type CommandEvidenceAuthority struct{}

func (CommandEvidenceAuthority) CompletedEvidence(ctx context.Context, subject EvidenceSubject) (bool, error) {
	querier, ok := QuerierFrom(ctx)
	if !ok {
		return false, ErrUnavailable
	}
	if subject.OperatingTenantID == uuid.Nil || subject.ExecutionID == uuid.Nil || subject.ExecutionActionID == uuid.Nil || subject.ShipmentID == uuid.Nil || subject.ShipmentTenantID == uuid.Nil || subject.CargoID == uuid.Nil {
		return false, ErrUnavailable
	}
	var present bool
	if err := querier.QueryRow(ctx, CommandEvidenceQuery,
		subject.OperatingTenantID,
		subject.ExecutionID,
		subject.ExecutionActionID,
		subject.ShipmentID,
		subject.ShipmentTenantID,
		subject.CargoID,
	).Scan(&present); err != nil {
		return false, ErrUnavailable
	}
	return present, nil
}
