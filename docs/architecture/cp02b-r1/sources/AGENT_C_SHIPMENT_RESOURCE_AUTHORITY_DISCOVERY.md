# Agent C — COMMERCIAL-MVP-CP02B-SHIPMENT-RESOURCE-AUTHORITY-DISCOVERY

Source transcript: `23fd2a92-808c-4ef6-98c5-aa8d77228cdd`
Baseline: `7755812522a788e54a123ed01991e8e39f0c1d53`

```text
AGENT=C
STAGE=COMMERCIAL-MVP-CP02B-SHIPMENT-RESOURCE-AUTHORITY-DISCOVERY
CURRENT_MAIN=7755812522a788e54a123ed01991e8e39f0c1d53
SHIPMENT_AUTHORITY_SOURCE=transport.shipments plus transport.transport_executions, transport.transport_execution_active_shipments, transport.transport_execution_actions. GET /internal/v1/shipments/{id}/ownership only confirms id AND tenant_id.
TENANT_BINDING=shipments.tenant_id is the source tenant. Execution uses operating_tenant_id. Action row stores both shipment_tenant_id and the execution operating tenant. Document intent requires documentTenantId = operatingTenantId. Shipment tenant may differ and must be copied from the action row.
COMPANY_BINDING=shipments.shipper_company_id and consignee_company_id are required. shipments.carrier_company_id is nullable and is the source company in the activation pin. transport_executions.carrier_company_id is the operating carrier and is NOT NULL. Current POD intent checks only CompanyExists(ownerCompanyId, documentTenantId) in the document database.
CARRIER_ASSIGNMENT_AUTHORITY=Activation pin uses shipments.carrier_company_id as source company and company.carrier_relationship_activation_authorizations for the operating carrier. A null shipment carrier is not an assignment.
CROSS_TENANT_AUTHORITY=company.carrier_relationship_heads.status must be ACTIVE and current_version_id must equal the locked version at activation. RELATIONSHIP_REVOKED is raised only in that activation transaction. A later revoke does not clear the execution or block POD evidence.
DRIVER_AUTHORITY=shipments.driver_id is set by AssignDriver only from CARRIER_ASSIGNED, ACCEPTED_BY_CARRIER, or VEHICLE_ASSIGNED. Execution driver_id and vehicle_id are separate and nullable. POD authorDriverId is a caller UUID and is not compared with either row.
POD_ELIGIBLE_STATES=CURRENT_GATE=actionType DELIVERY only. No shipment-status allowlist is enforced. Proposed read, without a state-machine change: action_type=DELIVERY, action.status=PENDING, revision status=ACTIVE, active shipment slot matches, shipment deleted_at IS NULL and status is not CANCELLED, execution driver_id and vehicle_id are present.
POD_ACTION_EVIDENCE_REUSE=Keep /internal/v1/pod-action-evidence intent, content, and complete. Legacy /internal/v1/pod-uploads stays denied. Shipment-service does not call the evidence API today.
TRUSTED_SERVICE_IDENTITY=Dedicated X-Internal-Service-Token already required by internalauth.Middleware. X-Internal-Service-Name=shipment-service is not authority. J-408-POD-LOW-001 stays open until the token is bound to the caller and the shipment proof is required.
SHIPMENT_RESOURCE_PROOF=shipment-service loads the action by operating_tenant_id, execution_id, and execution_action_id and returns the stored shipment_id, shipment_tenant_id, cargo_id, execution stop, operating carrier, driver_id, vehicle_id, action.version, revision id, and relationship head status/version. Document-service accepts that proof and does not trust body UUIDs.
RESOURCE_SUBSTITUTION_PROTECTION=A body shipmentId that differs from the action row is a conflict. The same idempotency key with a different shipment, tenant, cargo, driver, or company is already a conflict in replayIntent.
RESOURCE_TOCTOU_PROTECTION=Re-read the action version, active revision, driver, vehicle, and relationship head at intent and again before complete. If the action is no longer PENDING, the carrier or driver is gone, or the relationship head is not ACTIVE at the locked version, complete fails closed. Content stays bound to the stored intent pins and upload token.
REVOCATION_BEHAVIOR=A revoke after activation does not roll back the execution or delete completed evidence. New intent and in-flight complete deny when the head is not ACTIVE. Completed evidence remains immutable.
POD_IDEMPOTENCY=Existing tenant-scoped key: pin mismatch conflicts, replay rotates the upload token, uploaded content is a no-op when the object exists, and a completed intent returns the existing evidence. Use that key. Do not add a second idempotency store.
HTTP_E2E_PLAN=Replace seedCompletedPODFixture SQL in tests/bintrans-e2e-transport-flow/transport_flow_test.go. Drive shipment, carrier assignment, execution activation, and POD intent/content/complete over HTTP. Assert one documents.documents POD row and matching evidence pins. Negative cases: substituted shipment UUID, revoked relationship, non-PENDING action, missing driver, idempotency key reused for another shipment.
REQUIRED_FILES=services/shipment-service/internal/repository/pod_requirement_repository.go; services/shipment-service/internal/repository/transport_execution_repository.go; new shipment proof reader beside those repositories; services/shipment-service/internal/http/router.go; services/document-service/internal/service/pod_action_evidence_service.go; services/document-service/internal/http/handlers/pod_action_evidence_handler.go; services/document-service/internal/http/router.go; tests/bintrans-e2e-transport-flow/transport_flow_test.go
REQUIRED_TESTS=proof matches stored action; foreign shipment UUID denied; cross-tenant operating versus source tenant; null carrier, driver, or vehicle denied; relationship revoked after activation denied; action COMPLETED, FAILED, or CANCELLED denied; shipment CANCELLED denied; idempotency replay and pin conflict; intent then complete with version change denied; HTTP E2E without SQL POD insert.
AGENT_A_CONTRACT_DEPENDENCIES=One grant shape shared with Agent B. No parallel identity or authorization mechanism. No state-machine change. Legacy pod-uploads stays closed. Fail closed when shipment-service is unavailable. Service-name header is not proof.
AGENT_B_CONTRACT_DEPENDENCIES=Agent B verifies the grant in document-service NewRouter. This proof is the shipment resource section of that grant. Agent C does not define grant cryptography or open document create, attachment, or signing routes.
MIGRATION_REQUIRED=NO
IMPLEMENTATION_SCOPE_READY=YES
PRODUCT_CODE_CHANGED=NO
FINAL_VERDICT=DISCOVERY_COMPLETE
```
