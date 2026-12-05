# A2C POD evidence authority

This is the Controller design for the mandatory DELIVERY guard. It is not a migration file and it does not reserve migration number 000108.

## Topology

`infrastructure/docker-compose/docker-compose.yml` runs one `postgres:16` service. `shipment-service` and `document-service` use the same `DATABASE_URL` (`freight_platform`). Schemas `transport` and `documents` are migrated into that database. The confirm transaction can call a function in this database. It must not call document-service HTTP and it must not open a second pool connection.

`shipment_runtime` is `NOLOGIN`. `000105` grants it `USAGE` on schema `documents`, `SELECT` on `documents.documents`, and `SELECT` on `transport.transport_execution_pod_requirement_decisions`. It does not grant `SELECT` on `documents.pod_delivery_action_evidence`. This design does not add that grant and does not grant `SELECT` on schema `documents`.

## Function

Install the body in `podauthority.EvidenceFunctionSQL` as the migration role that owns `documents.pod_delivery_action_evidence`, `documents.pod_delivery_action_upload_intent`, `documents.documents`, and the transport execution tables. Do not change the owner to `shipment_runtime`.

```sql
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
```

The return value is one boolean. The function has no dynamic SQL and returns no document body, file bytes, or document id.

The evidence table has no `revision_id` and no action version. The function re-checks the live action against the execution's current `ACTIVE` revision. Action version stays a grant pin on the C1 proof path.

## Privilege matrix

| Role | Object | Privilege |
| --- | --- | --- |
| migration owner | function and the tables it reads | owner; `SECURITY DEFINER` reads as this role |
| `PUBLIC` | function | `EXECUTE` revoked |
| `shipment_runtime` | function | `EXECUTE` only |
| `shipment_runtime` | `documents.pod_delivery_action_evidence` | no `SELECT`, `INSERT`, `UPDATE`, or `DELETE` |
| `shipment_runtime` | `documents.pod_delivery_action_upload_intent` | no `SELECT`, `INSERT`, `UPDATE`, or `DELETE` |
| document-service runtime | evidence tables | unchanged writer; not granted by this design |

```sql
REVOKE ALL ON FUNCTION transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid) TO shipment_runtime;
```

Until this function and grant exist, `CommandEvidenceAuthority` fails closed. The protected-flow flag stays default false, so legacy confirms do not call it.

## Fixture limit

Shipment-service integration tests install this function in an isolated database. That fixture is not a production installation. `transport.delivery_disposition_cases` is migration `000093` and is outside the command harness, so `AUTHORIZE_RETURN` is not executed there. The PostgreSQL return check is a completed evidence row bound to the other cargo: it does not complete the original DELIVERY action.
