# Agent G A2G2 dependency contract

This is Agent C's contract for a future A2G2 0.1B2. It is not an implementation GO. PR #431 is not edited and is not the runtime contract.

Historical read: head `c2d07cb3b616b52349cd858f342ed82339b5884d`. At the start of this freeze PR #431 was OPEN DRAFT at `9cfbaedfa94d4bb7a029838e6c276d093ab97531`. Before publication that pull request merged as `add9272dddc1b48115b5cc2341f6f0855b4c5bfb`. This branch was not resynced. Where the merged note agrees, this document restates the rule against the pre-merge main `329a617ee2531c7312835ca2ed2d19efeee6ae14`.

Freeze additions: the writer is the restricted function, not an invoker trigger. The global order, including IncludeInRegister, is `GLOBAL_TRANSACTION_LOCK_ORDER.md`. B1, B2, and B3 line up with DWL stages in `IMPLEMENTATION_DECOMPOSITION.md`. B3 acceptance waits on explicit revocation. The billing reader still does not run until DWL-0.1B2 is migrated.

## Shared parent identity

The authoritative parent of a POD requirement decision is:

- `transport.transport_executions.id` plus `operating_tenant_id`
- `transport.transport_executions.current_revision_id` while that revision's `status` is `ACTIVE`
- `transport.transport_execution_actions.id` whose `action_type` is `DELIVERY` and whose stop, shipment, shipment tenant, and cargo match the decision

The current decision row is the highest `decision_version` for `(operating_tenant_id, execution_action_id)`. Both sides use that selection after their locks return.

## Locks

| Side | Order | Mode |
| --- | --- | --- |
| Reader, Agent G | execution, then revision, then action | `FOR SHARE` on each |
| Writer, Agent C | execution, then revision, then action | `FOR SHARE` on execution and revision, `FOR NO KEY UPDATE` on the action |

Ids of the same table are sorted by UUID text ascending. An existing `FOR UPDATE` on the execution, already held by shipment command, successor, disposition, or the financial guard, satisfies the writer execution step. The writer must not release it.

The reader holds `FOR SHARE` until its financial commit or rollback. The writer holds `FOR NO KEY UPDATE` until its decision commit or rollback.

## Fresh read

After the lock statements return, a new statement reads the latest decision. A join inside the locking statement is not that read. Details are in `POST_LOCK_SNAPSHOT_CONTRACT.md`.

If the revision, action pins, or operating tenant differ from the locked identity, the reader fails closed and does not commit the financial write. The writer raises the existing `POD_REQUIREMENT_SUBJECT_MISMATCH` or `POD_REQUIREMENT_REVISION_MISMATCH` and rolls back.

## Relationship binding

Company relationship pins stay server-owned. This contract does not re-check `company.carrier_relationship_heads` at decision insert. The current financial guard does not either. A missing relationship remains a fail-closed question for the activation and billing contracts, not a new column on the decision table.

This writer does not update `documents.documents` and does not add a rule that the document owner equals the carrier. PR #429 is on main and is the document ownership change. The owner-versus-carrier sentence in draft PR #431 is not treated as a runtime rule here.

## Rollback, idempotency, deadlock, retry

Rollback of the writer transaction removes the new decision row and releases the locks. The previous version remains the latest row.

The decision table has no idempotency key. A retried insert is a new version unless the writer first records the command in `transport.transport_execution_commands` under `(operating_tenant_id, idempotency_key)` and returns the stored result. That pattern already exists for successor and disposition. A second insert with a new key is a second version, not a replay.

PostgreSQL aborts one side of a deadlock. The retry boundary is the whole transaction. Do not catch the deadlock inside the trigger and continue. Do not retry a financial commit that may already have committed.

## Trigger bypass

Runtime `shipment_runtime` cannot disable the trigger while it is not the owner and not a superuser. The shared `freight` login is outside that claim until role separation. Agent G's billing login must be a non-owner, non-superuser role that is not a member of `freight`. It does not receive `INSERT` on the decision table and does not receive `EXECUTE` on `transport.pod_completed_delivery_evidence_exists`.

## Activation gates

| Gate | State on this baseline |
| --- | --- |
| `SHIPMENT_POD_PROTECTED_FLOW_ENABLED` | default false. `parseBool` in `services/shipment-service/internal/config/config.go` |
| Billing protected flow | no such flag in billing-register-service |
| Decision writer | not implemented. Do not activate a billing reader that depends on the action lock before the writer trigger is migrated |
| `AUTOPILOT_ENABLED` | not enabled by this contract |

## Ownership split

`AGENT_C_REQUIRED_IMPLEMENTATION_SCOPE`

- Extend `transport.validate_pod_requirement_decision_insert` so the `BEFORE INSERT` trigger locks execution, revision, and action in the order above, then re-reads, then keeps the current pin checks.
- Require one inserted row per statement.
- After the action lock, require `decision_version` to be one greater than the current max for that tenant and action.
- For `KNOWN`, require the named revision to be `ACTIVE` at re-read.
- Grant `INSERT` on the decision table to `shipment_runtime` only in that same future migration.
- Do not grant `INSERT` to `document_runtime` or to the billing login.
- Do not add `SECURITY DEFINER` to the trigger.
- Add the C-DWL tests that concern the writer. Do not mark them passed in advance.

`AGENT_G_REQUIRED_IMPLEMENTATION_SCOPE`

- Billing reader locks execution, revision, and action `FOR SHARE` in that order.
- Reads the latest decision only after those locks return.
- Fails closed when the fresh read disagrees with the locked identity.
- Holds the locks until the financial commit or rollback.
- Uses a dedicated non-superuser login that cannot `SET ROLE` to `freight` or `shipment_runtime`.
- Does not implement the decision trigger and does not take `FOR NO KEY UPDATE` on the action.

`AGENT_B_DEPENDENCY`

Document status updates of `documents.documents` take a non-key `UPDATE`, which is `FOR NO KEY UPDATE`, in `services/document-service/internal/repository/signing_repository.go` and `document_repository.go`. Agent G's `FOR SHARE` on the document row conflicts with that update. Agent C's action lock does not replace the document lock. Evidence rows stay immutable under `000099`. Cancellation remains a document status, not a decision update. Agent B does not insert POD requirement decisions.

`AGENT_A_DEPENDENCY`

Gateway write-authority minting stays fail-closed while `SHIPMENT_POD_PROTECTED_FLOW_ENABLED` is false (`services/shipment-service/cmd/server/main.go` lines 116–129). GRANT-018 HTTP is not part of this lock. This contract does not change the gateway.

## Not in either scope

No migration number. No staging or production apply. No runtime flag set to true. No declaration that CP-02B is complete. No claim that `FINANCIALLY_CLOSED` is authorized by a POD decision alone.
