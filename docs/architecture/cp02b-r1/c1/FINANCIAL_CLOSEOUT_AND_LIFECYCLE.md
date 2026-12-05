# C1 financial closeout and delivery/POD conflict

## Closeout predicate

Mandatory POD closeout is allowed only when `documents.pod_delivery_action_evidence` has a row for the operating tenant, execution, and delivery action.

`podauthority.FinancialCloseoutAllowed(podRequired, evidencePresent)` encodes that predicate. `podauthority.Service.EvidencePresent` reads only that table. A legacy upload intent is not accepted.

C1 does not call this predicate from the shipment status machine.

## Handoff, outside this change

| File | Owner | Required change |
| --- | --- | --- |
| `services/shipment-service/internal/domain/shipment.go` | Controller / later shipment change | `DOCUMENTS_COMPLETED` through `FINANCIALLY_CLOSED` still do not read POD evidence |
| `services/shipment-service/internal/repository/transport_execution_command_repository.go` | Controller | delivery confirm sets the action `COMPLETED` and can move the shipment to `DELIVERED` without evidence |
| `services/document-service` evidence writer | Agent B | persist `pod_delivery_action_evidence` only after a verified `pod.action.complete` grant |
| `tests/bintrans-e2e-transport-flow/transport_flow_test.go` | Agent A | remove the SQL POD fixture and close financially from the evidence row |

No finance-service runtime file is changed in C1.

## Existing state-machine conflict

R1 allows `pod.action.intent` and `pod.action.complete` only while `transport.transport_execution_actions.status` is `PENDING`.

The current delivery confirm updates that row from `PENDING` to `COMPLETED` in `fail`/`confirm` handling:

`services/shipment-service/internal/repository/transport_execution_command_repository.go` sets `status = 'COMPLETED'` where `status = 'PENDING'`, and when the shipment is `UNLOADING` it may transition the shipment to `DELIVERED` in the same transaction.

If that confirm runs before POD intent and complete, a later grant is denied and a mandatory financial closeout that waits for evidence stays blocked.

The shipment status graph itself does not require a POD row before `UNLOADING → DELIVERED`. C1 proof does not require the shipment to be `DELIVERED` before a `PENDING` delivery action can be authorized. That avoids the opposite cycle.

## Minimal controller solution, not applied

When `pod_required` is true, do not mark the DELIVERY action `COMPLETED` until `documents.pod_delivery_action_evidence` exists. Keep the action `PENDING` so intent, content, and a fresh complete grant can be minted first. Do not require a completed delivery before the intent exists. C1 does not rewrite that transition.
