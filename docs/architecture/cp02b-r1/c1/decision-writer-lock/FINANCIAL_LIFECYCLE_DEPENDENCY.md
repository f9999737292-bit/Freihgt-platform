# Financial lifecycle dependency

Read-only. No new shipment status. `FINANCIALLY_CLOSED_POD_ONLY_ALLOWED=NO`. This discovery does not start a financial lifecycle implementation.

## State owner

`SHIPMENT_FINANCIAL_STATUS_OWNER=shipment-service`.

The graph is `allowedStatusTransitions` in `services/shipment-service/internal/domain/shipment.go` lines 41–57:

`DELIVERED` → `DELIVERY_CONFIRMED` → `DOCUMENTS_COMPLETED` → `READY_FOR_BILLING` → `INCLUDED_IN_BILLING_REGISTER` → `FINANCIALLY_CLOSED`.

`manualStatusTransitions` repeats that chain from `DELIVERY_CONFIRMED` onward (lines 75–88). `ProtectedFinancialStatus` names `DOCUMENTS_COMPLETED`, `READY_FOR_BILLING`, `INCLUDED_IN_BILLING_REGISTER`, and `FINANCIALLY_CLOSED` (lines 94–100). `DELIVERY_CONFIRMED` is not in that set.

`ValidateStatusTransition` is the domain gate. `ShipmentRepository.updateStatus` is the write. It calls `rejectFinancialStatusWithoutPOD` only when `podFlow` is already on and the target status is protected (`shipment_repository.go` lines 523–526). The process enables `podFlow` only when `SHIPMENT_POD_PROTECTED_FLOW_ENABLED` parses as true (`cmd/server/main.go` lines 116–123). Empty and unknown values parse as false (`config.go` `parseBool`).

## Contract status

| Status | Contract on this main |
| --- | --- |
| `DOCUMENTS_COMPLETED` | One graph step after `DELIVERY_CONFIRMED`. When the flag is on and the shipment is execution-bound, the guard requires a current POD decision and completed evidence for each applicable `DELIVERY` action. When the flag is off, the graph step alone is enough |
| `READY_FOR_BILLING` | One graph step after `DOCUMENTS_COMPLETED`. Same guard. No settlement predicate in `ValidateStatusTransition` |
| `FINANCIALLY_CLOSED` | Last graph step, after `INCLUDED_IN_BILLING_REGISTER`. Same guard. POD evidence is not a sufficient condition. The previous statuses are required by the graph, and settlement, register close, and payment are not checked in this function |

`DOCUMENTS_COMPLETED_CONTRACT=GRAPH_STEP_PLUS_OPTIONAL_POD_GUARD`.

`READY_FOR_BILLING_CONTRACT=GRAPH_STEP_PLUS_OPTIONAL_POD_GUARD`.

`FINANCIALLY_CLOSED_CONTRACT=GRAPH_STEP_NOT_POD_ONLY`.

Outbox event types include the documents-completed transition (`services/shipment-service/internal/domain/outbox.go`). Failure of the guard returns `ExecutionCommandError` and `updateStatus` rolls back before history and outbox (`shipment_repository.go` lines 523–560). Replay of a shipment status command is the caller's idempotency, not a decision-version replay.

## What is not implemented

| Prerequisite | Where it would have to live | Found |
| --- | --- | --- |
| Settlement agreement | billing settlement tables and a shipment predicate | not in `ValidateStatusTransition` |
| Register inclusion rules beyond the status name | billing register | status `INCLUDED_IN_BILLING_REGISTER` exists. No register-item check in the shipment transition |
| Payment | payment-service | not in the shipment transition |
| Live billing evidence reader | billing-register-service | no decision read |
| Explicit evidence revocation row | documents or transport | no table. `000099` makes the evidence row immutable. Eligibility changes when `documents.documents.document_status` becomes `CANCELLED`, `ARCHIVED`, or `REJECTED`, which `000108` treats as not present |
| Explicit decision supersession as a required pointer | `supersedes_decision_id` | column and FK exist (`000098` lines 27 and 46–48). The insert trigger checks the pointer only when it is non-null. A newer version may omit it |
| Current POD policy table | `acceptance_policy_id` and `source_policy_id` columns | columns exist. No product writer fills them. No policy table is consulted by the insert trigger |

`REVOCATION_CONTRACT_STATUS=DOCUMENT_STATUS_ONLY`. A new document version does not revoke a pinned evidence row. There is no separate revocation command for `documents.pod_delivery_action_evidence`.

`SUPERSESSION_CONTRACT_STATUS=OPTIONAL_DECISION_POINTER`. A new decision version is the current row because readers order by `decision_version DESC`. That is append-only selection, not a proven supersession workflow. `CONTRACT_GAP=YES` for explicit evidence revocation and for a mandatory supersession record.

Active revision change is `CreateSuccessorRevision`: it sets the old revision `SUPERSEDED`, inserts a new `ACTIVE` revision, and points `current_revision_id` at it (`transport_execution_successor_repository.go` lines 151–177). The decision insert trigger does not require the named revision to be the current `ACTIVE` revision. The shipment financial guard does, in Go, after it locks the execution (`financial_pod_guard.go` lines 123–131). Those two rules differ. The future trigger should reject a `KNOWN` insert whose revision is not `ACTIVE` at re-read, so the database matches the guard. Old decision rows are not rewritten when a revision is superseded.

## Future task, not this stage

A later Controller task has to define business predicates for `READY_FOR_BILLING` and `FINANCIALLY_CLOSED` that include settlement, register, and payment, and that keep POD as one input. That task is blocked by the missing billing evidence reader, by this decision-writer lock, and by the revocation gap. It must not mark `FINANCIALLY_CLOSED` from a POD decision alone.

## Future financial-close scope

A later specification, separate from the decision writer, has to name the predicates for `DOCUMENTS_COMPLETED`, `READY_FOR_BILLING`, and `FINANCIALLY_CLOSED`: settlement state, register membership, payment, document status, the current decision, completed evidence, and the absence of an explicit revocation or supersession. `FINANCIALLY_CLOSED` stays more than a POD decision. That specification is not DWL-0.1B2 and does not change `allowedStatusTransitions`.

`FINANCIAL_RUNTIME_READY=NO`.
