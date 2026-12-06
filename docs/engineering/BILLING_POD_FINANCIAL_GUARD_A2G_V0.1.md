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

The first admission runs before `withAuditTx` and `withRegisterAuditTx`. The bound recheck runs inside that transaction on the same `pgx.Tx`. This build's authority does not open a connection and does not call HTTP.

Internal settlement and payable routes are reads. `SyncPaidFromObligation`, calculate, approve, mark-sent, mark-signed, and mark-paid do not insert a shipment charge. Closing documents copy an existing register. Empty register creation has no shipment yet. Those paths stay on their current rules.

## Protected decision

For an execution-bound shipment the authority must return every DELIVERY action and cargo. The latest server decision is the requirement. A client `pod_required` value is not read.

- `KNOWN` and `pod_required=false`: this gate adds no evidence demand. Settlement still uses `documents.documents` when the protected evidence flag is unset. Register item still requires the shipment status above.
- `KNOWN` and `pod_required=true`: `required_document_type` must be `POD`. An empty type is `POD_DOCUMENT_TYPE_MISSING`. Any other type is `POD_DOCUMENT_TYPE_REJECTED`. Every such action needs one completed `documents.pod_delivery_action_evidence` row. Document tenant equals operating tenant. Shipment tenant may differ from operating tenant and is checked on its own pin. The row is also pinned to execution, action, stop, shipment, and cargo. The action and the decision must belong to the current active revision. A completed upload intent is required. A cancelled, archived, rejected, or deleted document does not count. A `documents.documents` POD row does not replace the evidence row. Matching evidence sets `ProtectedEvidenceAccepted` so settlement does not also demand the legacy row.
- `UNKNOWN`, a missing decision, a missing action list, an inactive revision, a pin mismatch, a legacy-only document, or an authority error: the write is not started.

The billing actor is not a substitute for those tenants. A buyer is admitted only when the billing actor tenant equals the shipment tenant and the actor company is the buyer company. A carrier is admitted only when the billing actor tenant equals the operating tenant and the actor company is the carrier company. A foreign billing tenant is `POD_BILLING_TENANT_UNAUTHORIZED`. One billing tenant is never copied onto the shipment, operating, and document pins.
- A shipment that is not execution-bound stays on the legacy checks.

Completed evidence does not skip shipment status, actor, register status, or amount checks. Amount and VAT functions are unchanged. No payment is created.

## Sequence for Agent C

Shipment-service already rejects `DOCUMENTS_COMPLETED`, `READY_FOR_BILLING`, `INCLUDED_IN_BILLING_REGISTER`, and `FINANCIALLY_CLOSED` without completed evidence when `SHIPMENT_POD_PROTECTED_FLOW_ENABLED` is on. That check uses `transport.pod_completed_delivery_evidence_exists` on the locked execution. Billing does not call that function and does not set those statuses.

Settlement create is allowed at `DELIVERED` as well as `DOCUMENTS_COMPLETED` and `READY_FOR_BILLING`. It does not require or set those later shipment statuses. Register items require `DOCUMENTS_COMPLETED` or `READY_FOR_BILLING` and do not set them. Inclusion does not set `INCLUDED_IN_BILLING_REGISTER`. Register close requires billing status `PAID` and does not set `FINANCIALLY_CLOSED`. A POD row is not proof that the shipment is financially closed. Billing never waits for `FINANCIALLY_CLOSED`, so shipment close and settlement create do not form a cycle. Pricing, currency, VAT, and payment execution stay on their current functions.

## Transaction binding

`Admit` still runs before the billing write transaction. When the gate is enabled, the same admission is bound to that transaction:

- `FreightSettlementService.Create` and `IncludeInRegister` call `podguard.Recheck` on the open `pgx.Tx` before a new settlement or register link is inserted. An existing idempotency or inclusion row is returned without a second insert.
- `BillingRegisterService.AddItem` and `IncludeSettlement` lock `billing.billing_registers` `FOR UPDATE`, recheck, and compare the admitted shipment id with the row being written.
- `BillingRegisterService.Close` locks the register and `billing.billing_register_items` `FOR UPDATE`, then requires the locked shipment set to equal the set admitted before the transaction. A register that is already `CLOSED` returns that row. A changed set returns `POD_REGISTER_MEMBERSHIP_CHANGED` and does not update the status.

The recheck uses the open transaction as `podguard.Querier`. It does not call HTTP and it does not acquire another pool connection. This does not re-read evidence tables. Billing has no grant on those tables, so the evidence half of the check is only as strong as the injected authority. Production `UnavailableAuthority` fails in the first `Admit` and does not start the write. `TRANSACTIONAL_AUTHORITY_GUARANTEE` is `PARTIAL`.

## Evidence reader contract

`LIVE_READER_WIRED=NO`. `ProductionGate(true)` keeps `UnavailableAuthority`. Fixture tests construct `podguard.NewGate`. This change does not create a migration, does not grant a role, and does not call migration `000108`.

A future reader needs a separate Controller GO and a dedicated billing identity. That identity is not `shipment_runtime`. It must not receive `EXECUTE` on `transport.pod_completed_delivery_evidence_exists`. `xmax` is not a tenant authorization. Shipment status is not completed evidence. A broad `SELECT`, or a column grant without a proven row boundary, is not part of this contract.

When a reader is authorized, `Authority.Load` must call `podguard.QuerierFrom` during `Recheck` and read through that querier. The returned `ShipmentView` must carry separate shipment and operating tenants, the buyer and carrier companies, the execution id, the active revision, and one action per DELIVERY stop and cargo. Each action carries the current revision, the latest decision, `pod_required`, `required_document_type`, and evidence pins for operating tenant, document tenant, execution, action, stop, shipment, shipment tenant, and cargo, plus a completed intent and a live POD document. Document tenant equals operating tenant. The reader performs no HTTP and takes no second connection while the billing transaction holds locks.

### DB privilege still required

No privilege is granted here. A later Controller GO would name the exact row-isolated read for the pins above. Until that GO, production stays fail-closed.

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
