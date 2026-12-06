# C1 financial closeout and delivery/POD conflict

## Closeout predicate

Mandatory POD closeout is allowed only when `documents.pod_delivery_action_evidence` has a row for the operating tenant, execution, and delivery action.

`podauthority.FinancialCloseoutAllowed(podRequired, evidencePresent)` encodes that predicate. It is not the runtime enforcement of `FINANCIALLY_CLOSED`. The protected-flow guard in `ShipmentRepository.updateStatus` is the enforcement point.

`podauthority.Service.EvidencePresent` is a helper left from C1. The command guard does not call it. `shipment_runtime` has no `SELECT` on `documents.pod_delivery_action_evidence` (`000105` grants `documents.documents` and `transport.transport_execution_pod_requirement_decisions` only). Do not add that grant here.

## Handoff, outside this change

| File | Owner | Required change |
| --- | --- | --- |
| `services/shipment-service/internal/repository/financial_pod_guard.go` | shipment-service protected flow | when the flag is on, `DOCUMENTS_COMPLETED`, `READY_FOR_BILLING`, `INCLUDED_IN_BILLING_REGISTER`, and `FINANCIALLY_CLOSED` require valid completed evidence for every applicable DELIVERY action |
| `services/shipment-service/internal/repository/transport_execution_command_repository.go` | C1 protected flow | when `SHIPMENT_POD_PROTECTED_FLOW_ENABLED` is true, a mandatory DELIVERY confirm returns before mutation until matching evidence is reported; the legacy path is unchanged while the flag is false |
| `services/document-service` evidence writer and reader | Agent B | persist `pod_delivery_action_evidence` only after a verified `pod.action.complete` grant, and expose a read that matches the pins below |
| `tests/bintrans-e2e-transport-flow/transport_flow_test.go` | Agent A | remove the SQL POD fixture and close financially from the evidence row |

No finance-service runtime file is changed in C1.

## Existing state-machine conflict

R1 allows `pod.action.intent` and `pod.action.complete` only while `transport.transport_execution_actions.status` is `PENDING`.

The legacy delivery confirm updates that row from `PENDING` to `COMPLETED`, and when the shipment is `UNLOADING` it may transition the shipment to `DELIVERED` in the same transaction, before any POD evidence exists.

If that confirm runs before POD intent and complete, a later grant is denied and a mandatory financial closeout that waits for evidence stays blocked.

The shipment status graph itself does not require a POD row before `UNLOADING → DELIVERED`. C1 proof does not require the shipment to be `DELIVERED` before a `PENDING` delivery action can be authorized.

## Protected-flow guard

`SHIPMENT_POD_PROTECTED_FLOW_ENABLED` defaults false. While it is false, confirm keeps the legacy sequence and a configured PEM does not mint grants. The flag is not set true in compose, staging, or production.

When the flag is true, `confirmAction` calls the guard only for `DELIVERY`, after the shipment row is loaded and before cargo evidence, action completion, status history, or the `DELIVERED` transition. The guard reads the latest `transport.transport_execution_pod_requirement_decisions` row for that operating tenant and action (`ORDER BY decision_version DESC`). A missing row is not `pod_required=false`. `UNKNOWN`, a pin mismatch, a non-POD document type, a cancelled shipment, and a decision revision that is not the active revision fail closed before any delivery write. `KNOWN` and `pod_required=false` continues through the existing state machine. `KNOWN`, `pod_required=true`, and document type `POD` asks the injected `EvidenceAuthority` on the open command transaction.

The production wiring injects `CommandEvidenceAuthority` into the command repository and the shipment repository. Its only statement is `SELECT transport.pod_completed_delivery_evidence_exists(...)` on the open transaction. A missing function, a missing `EXECUTE` privilege, or any read error returns `POD_EVIDENCE_UNAVAILABLE` and the transaction rolls back. `UnavailableEvidenceAuthority` remains the nil-authority fallback and is not the protected-flow reader. Pickup confirm is not guarded. Historical shipments with no decision stay on the legacy path because the flag stays off. Migration `000108` installs the function.

Denial is inside the command transaction that already holds `transport.transport_executions` `FOR UPDATE`. The evidence reader must use that transaction. It must not acquire another pool connection and it must not call HTTP while the transaction is open.

## Evidence validity for Agent G

Agent G owns finance runtime. This change does not edit finance-service and does not grant a billing role `EXECUTE` or `SELECT`. Billing should consume the shipment status after shipment-service has applied the guard below. A billing database grant needs a separate Controller GO.

Evidence is valid only when `transport.pod_completed_delivery_evidence_exists` returns true. The caller must already have locked that execution in the same transaction. The function accepts the row only when its `xmax` is `pg_current_xact_id_if_assigned()`, then uses that row's operating tenant. A free tenant parameter and `app.tenant_id` are not authority. It requires `document_tenant_id` equal to that tenant, document type `POD`, a live document that is not `CANCELLED`, `ARCHIVED`, or `REJECTED`, `related_entity_type = 'SHIPMENT'` for the evidence shipment, a completed upload intent with the same pins, and the evidence version and file bound to that document. The action must sit on the execution's current `ACTIVE` revision and must not be `SUPERSEDED`. An upload intent, a file, or `document_upload_intent` without that completed row is not evidence. One evidence row does not cover another action or cargo. The evidence table has no revision or action-version column; revision applicability is the active revision check above, and action version remains a grant pin, not an evidence pin.

The latest `transport.transport_execution_pod_requirement_decisions` row is the requirement. A missing row and `UNKNOWN` are not `pod_required=false`. `KNOWN` with `pod_required=false` confirms through the existing machine and does not need the function to return true. `KNOWN` with `pod_required=true` and document type `POD` confirms only when the function returns true.

`confirmAction` moves `UNLOADING` to `DELIVERED` only when the protected flag is off, or when the flag is on and the decision is optional or the function returns true. `DELIVERY_CONFIRMED` stays an operational transition and does not call the function.

When the flag is on, `ShipmentRepository.updateStatus` reads server-owned `transport.transport_execution_active_shipments` and `transport.transport_execution_participants` before it looks at DELIVERY actions. A shipment with neither row is unbound and keeps the existing transition. A shipment with either row is execution-bound. A missing or inactive revision, an empty applicable DELIVERY set, a superseded action, or a cargo that does not match the participant row denies the transition. The guard locks those executions `FOR UPDATE` in sorted id order before the shipment update, then reads the binding and action set again. A set that changed after the lock denies the transition. `KNOWN` and `pod_required=false` keeps the existing financial conditions. `KNOWN`, `pod_required=true`, and document type `POD` requires the function to return true for every applicable action and cargo. A missing decision, `UNKNOWN`, a pin or revision mismatch, or a read error denies the transition. A denial rolls back the status update, status history, and outbox row. POD evidence is not settlement, payment, or register close, and it is not the only condition for `FINANCIALLY_CLOSED`: the existing status graph remains. `FinancialCloseoutAllowed` is still not the enforcement point.

`transport.pod_completed_delivery_evidence_exists` still accepts a row only when its `xmax` is the current transaction id. That stops an unlocked or forged call. It does not isolate tenants from `shipment_runtime`: `000103` already grants that role `UPDATE` on every execution, and those tables have no row security policy. A compromised runtime principal can lock another tenant's execution and then call the function.

## B1 evidence read

Agent B owns the evidence writer and the out-of-band GET. The confirm transaction does not call that HTTP route. A completed row used by the function matches only when all of these pins match the server-owned action:

- `operating_tenant_id` equals `document_tenant_id` and the operating tenant
- `execution_id`
- `execution_action_id`
- `shipment_id`
- `shipment_tenant_id`
- `cargo_id`

An upload intent, a file without that row, or a row for another tenant, execution, action, shipment, or cargo is not evidence. Until that reader is injected, the protected flow stays fail-closed. Tests use a contract fixture table and the same transaction; that fixture is not a production `documents` query.

## Financial closeout in the protected flow

`ValidateStatusTransition` still allows `DELIVERED → DELIVERY_CONFIRMED → DOCUMENTS_COMPLETED → READY_FOR_BILLING → INCLUDED_IN_BILLING_REGISTER → FINANCIALLY_CLOSED`. While the protected flag is off, those transitions do not read evidence. While it is on, the four financial statuses also require the evidence contract above for every applicable `DELIVERY` action. `DELIVERY_CONFIRMED` does not. `confirmAction` can still move `UNLOADING → DELIVERED` when the flag is off, or when the flag is on and the decision is optional or matching evidence is present. Finance-service and the Agent A SQL POD fixture are unchanged.
