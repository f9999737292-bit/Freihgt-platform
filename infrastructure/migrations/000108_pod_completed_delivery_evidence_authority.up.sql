-- CP-02B A2C evidence authority.
-- The migration role that executes this file owns the function. Do not change the owner to shipment_runtime.
-- SECURITY DEFINER is required so shipment_runtime receives a boolean without SELECT on the evidence tables.
-- The trusted operating tenant is the tenant of the execution row whose xmax is the current transaction id.
-- SELECT FOR UPDATE sets that xmax. p_operating_tenant_id is an assertion against that row.
-- This function does not read current_setting or any custom GUC.
-- Granted row locks are not stored in pg_locks, so this function does not read pg_locks.
-- A principal that already has UPDATE on transport.transport_executions can lock another tenant's execution.
-- This function does not remove that existing grant.

CREATE OR REPLACE FUNCTION transport.pod_completed_delivery_evidence_exists(
    p_operating_tenant_id uuid,
    p_execution_id uuid,
    p_execution_action_id uuid,
    p_shipment_id uuid,
    p_shipment_tenant_id uuid,
    p_cargo_id uuid
) RETURNS boolean
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM transport.transport_executions AS locked_execution
        JOIN transport.transport_execution_actions AS action
          ON action.id = p_execution_action_id
         AND action.shipment_id = p_shipment_id
         AND action.shipment_tenant_id = p_shipment_tenant_id
         AND action.cargo_id = p_cargo_id
         AND action.action_type = 'DELIVERY'
        JOIN transport.transport_execution_stops AS stop
          ON stop.id = action.execution_stop_id
         AND stop.execution_id = locked_execution.id
        JOIN transport.transport_execution_revisions AS revision
          ON revision.id = locked_execution.current_revision_id
         AND revision.execution_id = locked_execution.id
         AND revision.operating_tenant_id = locked_execution.operating_tenant_id
         AND revision.status = 'ACTIVE'
        JOIN transport.transport_execution_revision_actions AS link
          ON link.revision_id = revision.id
         AND link.action_id = action.id
         AND link.membership <> 'SUPERSEDED'
        JOIN documents.pod_delivery_action_evidence AS evidence
          ON evidence.operating_tenant_id = locked_execution.operating_tenant_id
         AND evidence.document_tenant_id = locked_execution.operating_tenant_id
         AND evidence.execution_id = locked_execution.id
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
         AND document.tenant_id = evidence.document_tenant_id
         AND document.document_type = 'POD'
         AND document.deleted_at IS NULL
         AND document.document_status NOT IN ('CANCELLED', 'ARCHIVED', 'REJECTED')
         AND document.related_entity_type = 'SHIPMENT'
         AND document.related_entity_id = evidence.shipment_id
        JOIN documents.document_versions AS document_version
          ON document_version.id = evidence.document_version_id
         AND document_version.document_id = document.id
        JOIN documents.document_files AS document_file
          ON document_file.id = evidence.document_file_id
         AND document_file.document_id = document.id
         AND document_file.document_version_id = document_version.id
        WHERE locked_execution.id = p_execution_id
          AND locked_execution.operating_tenant_id = p_operating_tenant_id
          AND locked_execution.xmax::pg_catalog.text = pg_catalog.pg_current_xact_id_if_assigned()::pg_catalog.text
    );
$$;

REVOKE ALL ON FUNCTION transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid) TO shipment_runtime;
