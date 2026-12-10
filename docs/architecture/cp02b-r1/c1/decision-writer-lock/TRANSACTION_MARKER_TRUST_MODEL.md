# Transaction marker trust model

Review package only. No table, trigger, or function is created.

## Why lock order is not enough

Execution, then revision, then action prevents a deadlock only when every writer uses that order. It does not stop a second call in the same transaction. The first call can hold action `...b`. The second call can lock action `...a` while both hold the execution `FOR SHARE`. Those action locks deadlock. Rollback then clears both, but the failure is still a deadlock rather than a deny. J-DWL-MED-002 asks for a database deny of the second call.

A proven lock order plus a whole-transaction retry is the recovery. It is not the prevention. `MARKER_REQUIRED=YES` for the second-call deny. The marker is not a substitute for the lock order.

## Proposed mechanism

A later table, unnumbered, owned by `freight_migrations`. One column is the current transaction id, taken from `pg_catalog.pg_current_xact_id()`, and it is the primary key. The function inserts that value before it locks an action. A second insert of the same id fails. The function turns that failure into `POD_REQUIREMENT_WRITER_DENIED` and the caller rolls back.

| Question | Answer |
| --- | --- |
| Creator | the function owner, inside the one writer function |
| Reader | the same function, by the unique insert |
| Writer authority | `INSERT` on the marker table is not granted to the login, to `PUBLIC`, or to `shipment_runtime` |
| Lifecycle | the row exists only while the transaction is open |
| Rollback | the insert disappears. The next attempt is a new transaction id |
| Commit | the row remains as history of a finished transaction id. A new transaction receives a new id and is not blocked by the old row |
| Retry | a new transaction, same idempotency key, at most three times after `40P01` |
| Several calls | the second call fails on the primary key |
| Authenticity | the id is assigned by PostgreSQL. The caller does not supply it |
| Forgery | the login cannot `INSERT` the row and cannot choose the transaction id |

## What is not a control

| Caller action | Result |
| --- | --- |
| `SET` a custom GUC | The caller can set and reset it. Not a control |
| `RESET` that GUC inside the transaction | Same. The marker must not be a GUC |
| Drop a temporary table | The login owns its temporary tables and can drop them. Not a control |
| Reuse a committed marker | The next transaction has a different id. The old row does not authorize it |
| Call another function that inserts a decision | A second definer that inserts without the marker is a bypass. The contract allows one writer function. No such function exists today |
| Pooled connection | A GUC or session setting survives `RELEASE` unless the pool resets it. A transaction-id row does not. The next checkout starts a new transaction and does not see the previous id as its own marker. The design forbids a session marker for this reason |

The login cannot set, reset, or forge the proposed row. That statement is about the proposed table. It is not true of a GUC, and the GUC is rejected.
