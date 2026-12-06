# Billing POD financial guard A2G v0.1

Owner: billing-register-service. Shipment status transitions stay with shipment-service. This gate does not update `DOCUMENTS_COMPLETED`, `READY_FOR_BILLING`, `INCLUDED_IN_BILLING_REGISTER`, or `FINANCIALLY_CLOSED`.

`BILLING_POD_PROTECTED_FLOW_ENABLED` defaults false. Leave it unset. Production wires `podguard.ProductionGate`. When the flag is false, settlement, register item, inclusion, and register close keep today's checks. When the flag is true, the process still has no live evidence reader: `UnavailableAuthority` fails closed before any billing write transaction.

## Writes covered

| Write | Service method | Existing prerequisite that remains |
| --- | --- | --- |
| `POST /v1/freight-settlements` | `FreightSettlementService.Create` | Actor, shipment status `DELIVERED`, `DOCUMENTS_COMPLETED`, or `READY_FOR_BILLING`, and documentary proof |
| `POST /v1/billing-registers/{id}/items` | `BillingRegisterService.AddItem` | Buyer, register `DRAFT` or `CALCULATED`, shipment `DOCUMENTS_COMPLETED` or `READY_FOR_BILLING` |
| `POST /v1/billing-registers/{id}/settlements` | `BillingRegisterService.IncludeSettlement` | Buyer, register item status, settlement inclusion rules |
| `POST /v1/freight-settlements/{id}/include-in-register` | `FreightSettlementService.IncludeInRegister` | Buyer, approved settlement |
| `POST /v1/billing-registers/{id}/close` | `BillingRegisterService.Close` | Buyer, register `PAID` |

The admission runs before `withAuditTx` and `withRegisterAuditTx`. It uses the caller's existing connection only through the injected authority. This build's authority does not open a connection and does not call HTTP.

Internal settlement and payable routes are reads. `SyncPaidFromObligation`, calculate, approve, mark-sent, mark-signed, and mark-paid do not insert a shipment charge. Closing documents copy an existing register. Empty register creation has no shipment yet. Those paths stay on their current rules.

## Protected decision

For an execution-bound shipment the authority must return every DELIVERY action and cargo. The latest server decision is the requirement. A client `pod_required` value is not read.

- `KNOWN` and `pod_required=false`: this gate adds no evidence demand. Settlement still uses `documents.documents` when the protected evidence flag is unset. Register item still requires the shipment status above.
- `KNOWN` and `pod_required=true`: every such action needs one `documents.pod_delivery_action_evidence` row pinned to the operating tenant, document tenant, execution, action, shipment, shipment tenant, and cargo. A `documents.documents` POD row does not replace it. Matching evidence sets `ProtectedEvidenceAccepted` so settlement does not also demand the legacy row.
- `UNKNOWN`, a missing decision, a missing action list, a pin mismatch, a legacy-only document, or an authority error: the write is not started.
- A shipment that is not execution-bound stays on the legacy checks.

Completed evidence does not skip shipment status, actor, register status, or amount checks. Amount and VAT functions are unchanged. No payment is created.

## Sequence for Agent C

Settlement create is allowed at `DELIVERED` as well as `DOCUMENTS_COMPLETED` and `READY_FOR_BILLING`. It does not require or set those later shipment statuses. Register items require `DOCUMENTS_COMPLETED` or `READY_FOR_BILLING` and do not set them. Inclusion does not set `INCLUDED_IN_BILLING_REGISTER`. Register close requires billing status `PAID` and does not set `FINANCIALLY_CLOSED`. Billing never waits for `FINANCIALLY_CLOSED`, so shipment close and settlement create do not form a cycle.

## Evidence reader contract

Agent C and the Controller own the live reader. Billing must not use `shipment_runtime`. The reader returns `podguard.ShipmentView` for the verified tenant and shipment. It runs before the billing write transaction, on a connection that the write transaction does not already hold. It does not call HTTP under that transaction and it does not call `pool.Acquire` while billing locks are held.

Until that reader exists, `LIVE_READER_WIRED=NO`. Fixture tests construct `podguard.NewGate`. Live SQL against `documents.pod_delivery_action_evidence` is not executed.

### DB privilege still required

A dedicated billing role, not `shipment_runtime`, needs `SELECT` only on:

- `transport.transport_execution_actions` and the active-revision row that lists DELIVERY actions for the shipment: execution id, action id, stop id, shipment id, shipment tenant, cargo id, action type
- `transport.transport_execution_pod_requirement_decisions`: `operating_tenant_id`, `execution_id`, `execution_action_id`, `execution_stop_id`, `shipment_id`, `cargo_id`, `decision_state`, `pod_required`, `required_document_type`, `decision_version`, `execution_revision_id`
- `documents.pod_delivery_action_evidence`: `operating_tenant_id`, `document_tenant_id`, `execution_id`, `execution_action_id`, `shipment_id`, `shipment_tenant_id`, `cargo_id`

No insert, update, or delete, and no schema-wide grant. This change adds no migration.

## E2E handoff for Agent A

Do not edit transport-flow E2E in this change. Do not insert a SQL POD row as the positive business case.

Public flow, in order, after a real completed evidence row exists for every mandatory DELIVERY action:

1. Shipment is `DELIVERED` for settlement create, or `DOCUMENTS_COMPLETED` / `READY_FOR_BILLING` for a direct register item. Billing does not perform those status transitions.
2. `POST /api/v1/freight-settlements` creates one settlement. Amount and VAT stay on the current formulas. A repeated idempotency key returns that settlement and does not insert another.
3. Shipment reaches `DOCUMENTS_COMPLETED` or `READY_FOR_BILLING` through shipment-service.
4. `POST /api/v1/billing-registers` creates the register header.
5. `POST /api/v1/billing-registers/{id}/settlements` or `POST /api/v1/freight-settlements/{id}/include-in-register` links the settlement. A second call returns the existing link and does not insert a second item.
6. Later register calculate, approve, closing documents, and `POST /api/v1/billing-registers/{id}/close` stay available only under their current status rules. Close still requires `PAID`. Billing close does not set shipment `FINANCIALLY_CLOSED`.

Negative assertions while the protected flag is on:

- Missing mandatory evidence, unknown decision, foreign tenant, or wrong action or cargo: no new settlement, register item, or inclusion row.
- A legacy `documents.documents` POD alone: no new protected settlement or item.
- Unauthorized actor: no settlement or register write.
- Evidence for one stop or one cargo does not admit the others.
- Flag off: today's `documents.documents` settlement check and status checks still succeed.

The flag is off in this build, so the positive protected HTTP path is not live.
