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

Yes. A concurrent transaction can commit one of those changes after the recheck statement and before the billing commit. The billing insert does not read the evidence again, so READ COMMITTED will commit the financial row. That is the residual MED-002 window. It is closed only if the recheck holds locks that make the concurrent writer wait until the billing transaction ends.

A new decision version is an INSERT. Locking the previous decision row does not block that insert. The decision writer must lock `transport.transport_execution_actions` for that action before inserting the version, and the reader must lock the same action. The current decision insert path is not shown to take that lock. Until it does, a decision change remains a residual window. This discovery does not mark the authority fully transactional.

## Lock order

When the register id is already known, the billing transaction locks it before any evidence lock. Paths that lock the register first must not later run a reader that locks the register again after evidence locks.

1. `billing.billing_registers` `FOR UPDATE`, when this write has a register.
2. `billing.billing_register_items` `FOR UPDATE`, on close, ordered by item id.
3. `transport.transport_executions` `FOR KEY SHARE`, sorted by id.
4. `transport.transport_execution_revisions` for `current_revision_id`, `FOR KEY SHARE`, sorted by id.
5. `transport.transport_execution_actions` for the applicable DELIVERY actions, `FOR KEY SHARE`, sorted by id.
6. The latest decision row, `FOR KEY SHARE`, sorted by id.
7. `documents.documents`, `FOR KEY SHARE`, sorted by id.
8. `documents.pod_delivery_action_upload_intent`, `FOR KEY SHARE`, sorted by id.

The evidence row is not locked for mutation because its trigger rejects updates. The document and the intent are the mutable parents. Locks are taken inside the definer function on the caller's transaction, so they release on commit and on rollback. Billing is not granted UPDATE.

Two billing transactions that follow this order wait instead of deadlocking. A deadlock appears if one path locks an execution before a register and another path locks that register before the execution. Create-settlement has no register, so it starts at step 3. Close, add item, and include-settlement start at step 1. They do not cycle with create-settlement. Include-in-register must recheck and take steps 3 through 8 before it inserts a new register, and it must not lock an existing foreign register after those steps.

Shipment's financial guard locks executions `FOR UPDATE` in sorted id order and then calls `000108`. `FOR UPDATE` conflicts with `FOR KEY SHARE`, so shipment and billing wait. They do not deadlock unless billing inverts the execution id order. Billing uses the same ascending id order.

## Scenario results

| Scenario | Boundary | Expected result | Rollback | Deadlock | Idempotency |
| --- | --- | --- | --- | --- | --- |
| Evidence document cancelled, archived, rejected, or deleted after the first Admit | Same billing tx, locks 7 then the proof | Recheck deny | No financial insert | Low if order is kept | Retry denies again |
| Intent no longer `completed` | Lock 8 | Deny | Same | Low | Same |
| Active revision replaced | Locks 3 and 4 | Deny `POD_REVISION_STALE` | Same | Waits for shipment's execution lock | Same |
| Decision changed, writer locks the action | Locks 5 and 6 | Deny when the new latest row is not the admitted policy | Same | Waits | Same |
| Decision inserted without the action lock | READ COMMITTED statement snapshot | Residual allow. Not accepted as closed | n/a | None | Must not be treated as success of MED-002 |
| Newer document version row, same pinned file | Pin check only | Still valid under the `000108` pin rule | n/a | None | Open only if Controller requires latest-version supremacy |
| Owner company on the document changes | Lock 7 | Deny when it no longer equals evidence `owner_company_id` | Same | Low | Same |
| Register membership changes | Locks 1 and 2 | `POD_REGISTER_MEMBERSHIP_CHANGED`, status unchanged | Close update is not executed | Waits on the register | Already `CLOSED` returns the row without a second close |
| Concurrent settlement create | Unique shipment settlement inside the tx, after recheck | One insert. The other returns the existing row or conflicts | The loser rolls back its insert | Low | Existing idempotency key returns the row and does not insert |
| Concurrent inclusion | Register lock then recheck | One link. The other sees the existing link | Second insert rolls back | Low | Second call returns the existing item |
| Concurrent close | Register and items locked | One close, or membership conflict | Status update stays in the tx | Low | Repeat close of `CLOSED` returns it |

Commit order is: locks, recheck read, local billing mutation, commit. The authorization result is the recheck result, not the first Admit. A deny returns an error from the transaction callback, and `Rollback` runs from the existing `defer`. A serialization or lock error is a retry of the whole request, not a partial commit. The retry uses the same idempotency key and must not create a second settlement or a second register item.
