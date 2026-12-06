# Transaction lock order

Billing begins transactions with `pool.Begin` and no isolation argument. The session default is READ COMMITTED. READ COMMITTED does not keep one snapshot for the whole transaction. `pgx.Tx` being the querier only means later statements share the transaction's locks and will roll back together. It does not freeze evidence that those statements do not lock.

## Stale window

`documents.pod_delivery_action_evidence` cannot be updated. `trg_pod_delivery_action_evidence_identity` rejects every UPDATE. Revocation is a change to a different row:

- `documents.documents.document_status` or `deleted_at`
- `documents.pod_delivery_action_upload_intent.status`
- `transport.transport_execution_revisions.status` and `transport.transport_executions.current_revision_id`
- a new `transport.transport_execution_pod_requirement_decisions` row with a higher `decision_version`
- `documents.documents.owner_company_id` or `tenant_id`
- `billing.billing_register_items` membership

A concurrent transaction can commit one of those changes after a statement that did not lock the row. `FOR KEY SHARE` does not stop an ordinary non-key `UPDATE`. The reader lock that conflicts with that update is `FOR SHARE`, as recorded in `LOCK_COMPATIBILITY_MATRIX.md`. After the locking statement returns, the reader reads the row again. A snapshot taken before the wait is not the authorization result.

A new decision version is an INSERT. Locking the previous decision row does not block that insert. Two `FOR SHARE` locks also do not block each other, so the decision writer takes `FOR NO KEY UPDATE` on the action, which conflicts with the reader's `FOR SHARE`. `validate_pod_requirement_decision_insert` selects the action and does not lock it. `PODRequirementRepository` does not insert. Integration tests insert directly. Until a later trigger takes `FOR NO KEY UPDATE` on the action in the agreed order, an unlocked insert remains a phantom. `DECISION_WRITER_RUNTIME_IMPLEMENTATION_ALLOWED=NO`.

## Lock order

When the register id is already known, the billing transaction locks it before any evidence lock. Paths that lock the register first must not later run a reader that locks the register again after evidence locks.

1. `billing.billing_registers` `FOR UPDATE`, when this write has a register.
2. `billing.billing_register_items` `FOR UPDATE`, on close, ordered by item id.
3. `transport.transport_executions` `FOR SHARE`, sorted by id.
4. `transport.transport_execution_revisions` for `current_revision_id`, `FOR SHARE`, sorted by id.
5. `transport.transport_execution_actions` for the applicable DELIVERY actions, `FOR SHARE`, sorted by id.
6. After step 5 returns, read the latest decision. Do not lock the old decision row in place of the action.
7. `documents.documents` `FOR SHARE`, sorted by id, then re-read status, `deleted_at`, and `owner_company_id`.
8. `documents.pod_delivery_action_upload_intent` `FOR SHARE`, sorted by id, then re-read `status`.
9. `documents.pod_delivery_action_evidence` `FOR SHARE` so a `DELETE` waits. The update trigger already rejects changes.

The evidence row is not locked for mutation because its trigger rejects updates. The document and the intent are the mutable parents. Locks are taken inside the definer function on the caller's transaction, so they release on commit and on rollback. Billing is not granted UPDATE.

Two billing transactions that follow this order wait instead of deadlocking. A deadlock appears if one path locks an execution before a register and another path locks that register before the execution. Create-settlement has no register, so it starts at step 3. Close, add item, and include-settlement start at step 1. They do not cycle with create-settlement. Include-in-register must recheck and take steps 3 through 9 before it inserts a new register, and it must not lock an existing foreign register after those steps.

The decision writer locks the execution before the revision and the revision before `FOR NO KEY UPDATE` on the action. Locking the action first, then waiting for the execution, deadlocks with a billing transaction that already holds the execution `FOR SHARE` and is waiting for the action.

Shipment's financial guard locks executions `FOR UPDATE` in sorted id order and then calls `000108`. `FOR UPDATE` conflicts with billing's `FOR SHARE`. Both use ascending execution ids, so they wait. They do not deadlock on that order.

## Scenario results

| Scenario | Boundary | Expected result | Rollback | Deadlock | Idempotency |
| --- | --- | --- | --- | --- | --- |
| Evidence document cancelled, archived, rejected, or deleted after the first Admit | Same billing tx, locks 7 then the proof | Recheck deny | No financial insert | Low if order is kept | Retry denies again |
| Intent no longer `completed` | Lock 8 | Deny | Same | Low | Same |
| Active revision replaced | Locks 3 and 4 | Deny `POD_REVISION_STALE` | Same | Waits for shipment's execution lock | Same |
| Decision changed, writer locks the action | Locks 5 and 6 | Deny when the new latest row is not the admitted policy | Same | Waits | Same |
| Decision inserted without the action lock | READ COMMITTED statement snapshot | Residual allow. Not accepted as closed | n/a | None | Must not be treated as success of MED-002 |
| Newer document version row, same pinned file | Pin check only | Still eligible. Decision 003: a new version is not revocation | n/a | None | Historical version stays an audit row |
| Owner company on the document changes | Lock 7 | Deny when it no longer equals evidence `owner_company_id` | Same | Low | Same |
| Register membership changes | Locks 1 and 2 | `POD_REGISTER_MEMBERSHIP_CHANGED`, status unchanged | Close update is not executed | Waits on the register | Already `CLOSED` returns the row without a second close |
| Concurrent settlement create | Unique shipment settlement inside the tx, after recheck | One insert. The other returns the existing row or conflicts | The loser rolls back its insert | Low | Existing idempotency key returns the row and does not insert |
| Concurrent inclusion | Register lock then recheck | One link. The other sees the existing link | Second insert rolls back | Low | Second call returns the existing item |
| Concurrent close | Register and items locked | One close, or membership conflict | Status update stays in the tx | Low | Repeat close of `CLOSED` returns it |

Commit order is: locks, recheck read, local billing mutation, commit. The authorization result is the recheck result, not the first Admit. A deny returns an error from the transaction callback, and `Rollback` runs from the existing `defer`. A serialization or lock error is a retry of the whole request, not a partial commit. The retry uses the same idempotency key and must not create a second settlement or a second register item.
