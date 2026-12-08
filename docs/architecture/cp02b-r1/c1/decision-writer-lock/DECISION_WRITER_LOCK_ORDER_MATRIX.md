# Decision writer lock-order matrix

Official row-lock conflicts are Table 13.3 of https://www.postgresql.org/docs/current/explicit-locking.html (PostgreSQL 19 documentation, section 13.3.2).

| Requested \ held | FOR KEY SHARE | FOR SHARE | FOR NO KEY UPDATE | FOR UPDATE |
| --- | --- | --- | --- | --- |
| FOR KEY SHARE | compatible | compatible | compatible | waits |
| FOR SHARE | compatible | compatible | waits | waits |
| FOR NO KEY UPDATE | compatible | waits | waits | waits |
| FOR UPDATE | waits | waits | waits | waits |

`FOR KEY SHARE` does not block an ordinary non-key `UPDATE`. That update takes `FOR NO KEY UPDATE`. `FOR SHARE` conflicts with `FOR NO KEY UPDATE` and with `FOR UPDATE`. `FOR SHARE` does not conflict with another `FOR SHARE` or with `FOR KEY SHARE`.

`KEY_SHARE_LIMITATION_VERIFIED=YES` from that table. No local disposable proof was run in this discovery. The table is the authority for the recommendation.

## Why the current insert misses the reader

An `INSERT` into `transport.transport_execution_pod_requirement_decisions` checks foreign keys with `FOR KEY SHARE` on the execution, action, stop, shipment, cargo, and revision when those keys are non-null. `validate_pod_requirement_decision_insert` adds a plain `SELECT` (`000098` lines 136–167).

A reader that holds only `FOR SHARE` on the execution and the action does not conflict with `FOR KEY SHARE`. The insert proceeds, commits a new `decision_version`, and the reader can commit using the version it read earlier. Locking an old decision row does not block that insert.

A reader that holds `FOR UPDATE` on the execution does conflict with `FOR KEY SHARE`. Current shipment confirm and the financial guard hold that mode before they read the decision. An insert that names that execution waits. That closure is incidental to the execution lock. It disappears for a reader whose execution lock is only `FOR SHARE`.

## Proposed modes

`RECOMMENDED_READER_LOCK=FOR SHARE` on execution, current revision, and applicable actions.

`RECOMMENDED_WRITER_LOCK=FOR SHARE` on execution and revision, then `FOR NO KEY UPDATE` on the action, unless the writer transaction already holds `FOR UPDATE` on that execution. Do not drop `FOR UPDATE` to `FOR SHARE` in the middle of a transaction. The first lock on a row must be the strongest mode that transaction will need. PostgreSQL 13.3.4 states that rule as the deadlock defense.

`EXECUTION_REVISION_ACTION_LOCK_ORDER=execution, then revision, then action`.

Sort multiple execution ids and multiple action ids by their canonical UUID text, ascending, the same way `lockFinancialExecutions` sorts (`financial_pod_guard.go` lines 191–193). Sorting inside one table does not by itself prevent a deadlock when two transactions take different tables in different orders. The cross-table order above is the requirement. UUID sorting is only the order inside one table.

## Row matrix

| TABLE | ROW_IDENTITY | AUTHORITATIVE_FIELDS | EXISTING_WRITER | EXISTING_LOCK_MODE | PROPOSED_READER_LOCK | PROPOSED_WRITER_LOCK | LOCK_CONFLICT | LOCK_ACQUISITION_ORDER | POST_LOCK_REVALIDATION | COMMIT_GUARANTEE | PHANTOM_RISK |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `transport.transport_executions` | `id` | `operating_tenant_id`, `current_revision_id` | command, successor, disposition, financial guard | `FOR UPDATE` | `FOR SHARE` | `FOR SHARE`, or the `FOR UPDATE` already held | reader `FOR SHARE` waits on writer `FOR UPDATE`; writer `FOR SHARE` waits on reader only if reader holds `FOR UPDATE` or `FOR NO KEY UPDATE` | 1, sorted by id | `operating_tenant_id` and `current_revision_id` match the locked snapshot used for the decision | held until commit or rollback | A new execution row is a different id. The binding recheck already fails closed when the active slot changes. This lock does not by itself block a decision insert |
| `transport.transport_execution_revisions` | `id` of `current_revision_id` | `execution_id`, `operating_tenant_id`, `status` | successor sets `status` to `SUPERSEDED` | `UPDATE` takes `FOR NO KEY UPDATE` because `transport_execution_revisions_one_active_idx` is partial | `FOR SHARE` | `FOR SHARE` | reader `FOR SHARE` waits on the status update | 2, after the execution lock, sorted by id | `status = ACTIVE`, same execution, same operating tenant | status cannot commit to `SUPERSEDED` while the reader holds `FOR SHARE` | Replacing the revision by inserting a new revision row is a different id. The execution lock covers `current_revision_id`. Re-read it after the execution lock returns |
| `transport.transport_execution_actions` | `id` | `action_type`, stop, shipment, shipment tenant, cargo, `status` | command `loadAction` | `FOR UPDATE` on confirm | `FOR SHARE` | `FOR NO KEY UPDATE` before insert | reader `FOR SHARE` waits on writer `FOR NO KEY UPDATE` and on command `FOR UPDATE` | 3, after the revision lock, sorted by id | action still `DELIVERY` and pins still match the decision | a new decision row for that action cannot commit while the reader holds `FOR SHARE` | Insert of a decision is the phantom. `FOR KEY SHARE` from the FK does not close it. `FOR NO KEY UPDATE` does |
| `transport.transport_execution_stops` | `id` | `execution_id`, `operating_tenant_id` | command `loadStop` | `FOR UPDATE OF stop` | none in this protocol | none beyond the FK `FOR KEY SHARE` taken by the insert | command `FOR UPDATE` waits against that FK share | after execution on the command path; not a new writer step | stop still belongs to the locked execution | command already serializes on the execution `FOR UPDATE` | A decision whose stop moved fails `POD_REQUIREMENT_SUBJECT_MISMATCH` after re-read |
| `transport.shipments` | `(id, tenant_id)` | `status`, `version` | `updateStatus` | `UPDATE` row lock, after the financial execution lock | not part of the decision protocol | not part of the decision protocol | financial path locks execution, then updates shipment. Command locks execution, then shipment | keep execution before shipment | existing financial fingerprint | shipment status update stays in the same transaction as the guard | Decision insert does not need the shipment lock if the action pin is rechecked |
| `transport.transport_execution_pod_requirement_decisions` | new `id` | `decision_version`, state, pins, `supersedes_decision_id` | none in product code | insert trigger takes no lock | do not lock the old decision as a substitute for the action | insert after the action lock | an old-row lock does not conflict with a new-row insert | after action `FOR NO KEY UPDATE` | latest version re-read in a new statement | reader that holds the action `FOR SHARE` cannot see a newer committed version appear before it commits | The new row is the phantom if the action was not locked in a conflicting mode |
| `documents.pod_delivery_action_evidence` | evidence id | immutable pins | document-service insert | update trigger rejects mutation | Agent G `FOR SHARE` when that reader exists | not this writer | separate from the action decision lock | after the action lock in the G reader | G re-reads document status | evidence update is already rejected | A new evidence row is a different id. It does not supersede a decision |
| `documents.documents` | document id | `document_status`, `deleted_at`, owner, type | document-service status update | non-key `UPDATE` is `FOR NO KEY UPDATE` | Agent G `FOR SHARE` | not this writer | `FOR SHARE` waits on status update | G's order, after actions | re-read status after that lock | status cannot change while G holds `FOR SHARE` | A new document version is not revocation. See the financial dependency |

## Existing shipment lock paths

| Operation | Order actually taken | Reference |
| --- | --- | --- |
| Execution command, including delivery confirm | execution `FOR UPDATE`, later action `FOR UPDATE`, stop `FOR UPDATE`, shipment `FOR UPDATE`, then decision `SELECT` | `Execute` lines 75–80; `confirmAction` lines 501, 511, 534, 539–540 |
| Financial status guard | shipment `SELECT` without a lock, execution `FOR UPDATE` in sorted id order, binding re-read, decision `SELECT`, then `UPDATE` shipment | `shipment_repository.go` lines 523–530; `financial_pod_guard.go` lines 51–89 |
| Successor revision | execution `FOR UPDATE`, then `UPDATE` revision status, then insert the new revision, then update `current_revision_id` | `transport_execution_successor_repository.go` lines 85–177 |
| Disposition | execution `FOR UPDATE`, later disposition case `FOR UPDATE` | `transport_execution_disposition_repository.go` lines 487–494 and 868–874 |
| Activation recheck | shipment `FOR UPDATE`, cargo `FOR UPDATE`, then driver and vehicle `FOR UPDATE`. No execution row exists yet | `transport_execution_activation.go` lines 259–326 |
| Outbox claim | `FOR UPDATE SKIP LOCKED` on the outbox, not on the execution | `outbox_queries.go` line 32 |

Return and redirect use the disposition execution lock and then read completed actions. They do not insert a POD requirement decision.

## Inversion counterexamples

These are lock-order failures. They are not claims that a product decision writer already deadlocks.

1. Writer locks the action `FOR NO KEY UPDATE`, then waits for the execution. Reader already holds the execution `FOR SHARE` and waits for the action `FOR SHARE`. Each waits for the other. PostgreSQL aborts one with a deadlock. UUID sorting of actions does not prevent it, because the two transactions took the tables in opposite orders.

2. Two writers insert decisions for two actions of the same execution and both hold the execution only `FOR SHARE`, which is compatible. Writer A locks action id `...b` then `...a`. Writer B locks `...a` then `...b`. They deadlock on the actions. The same pattern exists for one multi-row `INSERT` whose `BEFORE INSERT` trigger locks actions in input order while a reader locks the same actions in sorted order. `MULTI_ROW_INSERT_CONTRACT=ONE_ROW_PER_INSERT`. A future statement that inserts more than one decision row is C-DWL-013 and is not accepted by sorting alone.

3. Two different executions do not share the execution row. They deadlock only if they also take a shared row, such as the same shipment, in opposite orders. Current financial and command paths both lock the execution before the shipment, so they wait on the execution instead of cycling. Activation locks the shipment before the new execution row exists. It does not lock an existing execution in `recheckActivationSubjects`. A future decision writer must not lock the shipment before the execution, or it can cycle with activation if both then need the same shipment and the same execution.

4. Successor holds the execution `FOR UPDATE` and then updates the revision. A decision writer that waits on that execution never reaches the revision lock until the successor commits. That pair does not invert. A decision writer that locked the revision `FOR SHARE` before the execution would wait on the successor's revision update while the successor waits for the execution lock the writer already skipped. That is another cross-table inversion. The approved order forbids it.

5. Foreign-key `FOR KEY SHARE` during the insert can wait on a command that holds the stop or the shipment `FOR UPDATE`. Current command holds the execution `FOR UPDATE` first, so the insert waits on the execution and does not reach the stop check while the command still holds the stop. A writer that inserted before locking the execution could take `FOR KEY SHARE` on the stop, then wait for the execution, while the command holds the execution and waits for the stop. The trigger must lock the execution before the `INSERT` body checks the other foreign keys. Implementing the locks inside `BEFORE INSERT` does that only if the function locks the execution before it touches the action, and the caller has not already locked the action.

`DEADLOCK_ANALYSIS=INVERSIONS_EXIST_IF_ORDER_IS_REVERSED`. Consistent execution-then-revision-then-action order removes counterexamples 1 and 4 for a single action. It does not remove counterexample 2 for unsorted multi-row inserts. Deadlock recovery remains PostgreSQL abort of one transaction. The application retries the whole transaction. A retry is not safe unless the decision write is idempotent. The decision table has no idempotency key. The existing command uniqueness is `(operating_tenant_id, idempotency_key)` on `transport.transport_execution_commands`. A future decision command can use that existing table. This discovery does not add a column or a table.

`LOCK_ORDER_INVERSION_ANALYSIS=COMPLETE_FOR_THE_PATHS_ABOVE`. Paths that lock only through SQL functions in `000103` (`record_activation` and pin propagation) were not line-audited as decision writers. They do not insert into the decision table. A future implementation still has to confirm it does not call them while holding the action lock and before the execution lock.
