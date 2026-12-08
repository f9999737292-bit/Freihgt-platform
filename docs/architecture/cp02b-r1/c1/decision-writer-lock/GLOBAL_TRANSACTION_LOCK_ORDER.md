# Global transaction lock order

The shipment-service order is not the global order. Billing and shipment share execution, revision, and action rows. Billing also locks registers. A path that locks a register after an execution, while another path locks that execution after the register, deadlocks. PostgreSQL aborts one transaction (`40P01`). Sorting UUIDs inside one table does not remove that cross-table cycle.

## Authority segment

Both sides use this segment:

1. `transport.transport_executions` sorted by id.
2. `transport.transport_execution_revisions` for the current revision, sorted by id.
3. `transport.transport_execution_actions` sorted by id.

Reader mode is `FOR SHARE` on all three. Writer mode is `FOR SHARE` on the execution and the revision, and `FOR NO KEY UPDATE` on the action. An execution `FOR UPDATE` already held by shipment command, successor, disposition, or the financial guard satisfies the writer execution step. Do not release it.

The decision `SELECT` is a later statement. `POST_LOCK_SNAPSHOT_CONTRACT.md` still applies.

The shipment writer does not lock `billing.billing_registers` or `billing.billing_register_items`.

## Register segment

When the register id is known at the start of the billing transaction, Agent G locks, before the authority segment:

1. `billing.billing_registers` `FOR UPDATE`.
2. `billing.billing_register_items` `FOR UPDATE`, item ids ascending.

Close and add-item already know the register. `lockRegisterByIDTx` is that `FOR UPDATE` (`services/billing-register-service/internal/repository/billing_settlement_link_repository.go` lines 241–247). Those paths must keep the register lock in front of any future execution `FOR SHARE`.

## IncludeInRegister

On this main, `FreightSettlementRepository.IncludeInRegister` begins a transaction, calls `recheckBoundShipment`, then `includeSettlementInRegisterTx` (`freight_settlement_repository.go` lines 608–622). The include helper inserts or updates `billing.billing_registers` by `(tenant_id, register_number)` and only then inserts the item (lines 779–816). It does not take `FOR UPDATE` before that insert. `ON CONFLICT DO UPDATE` locks the existing register row as part of the write, after the recheck.

If a future recheck locks the execution first, and the conflict update then locks an existing register, that transaction is authority-before-register. A close that already holds the register and waits for the same execution is register-before-authority. Those two orders cycle.

Joint rule for Agent G, not implemented here and not edited into PR #431:

- If the register id is known, lock the register and its items, then the authority segment, then the fresh decision read, then the billing mutation.
- If the register id is not known, run the authority segment and the fresh decision read first, then insert a new register. If the insert conflicts with an existing register, roll back and retry in a new transaction that locks that register id first. Do not `UPDATE` the existing register in the transaction that already holds the execution lock.

Create-settlement has no register, so it starts at the authority segment. It does not cycle with close as long as close locks the register first and create-settlement never locks a register.

## What current shipment locks do

| Path | Order on this main | Register |
| --- | --- | --- |
| Command confirm | execution `FOR UPDATE`, action `FOR UPDATE`, stop `FOR UPDATE`, shipment `FOR UPDATE` | none |
| Financial guard | execution `FOR UPDATE`, then shipment `UPDATE` | none |
| Successor | execution `FOR UPDATE`, then revision `UPDATE` | none |
| Activation recheck | shipment and cargo `FOR UPDATE` before the new execution exists | none |

Command confirm locks the action before the stop. The decision writer does not lock the stop except for the foreign-key `FOR KEY SHARE` taken by the insert. The function takes the execution lock before that insert, so it does not acquire the stop share while a command holds the execution and is waiting for the stop.

## Multiple calls

One writer call locks one execution, one revision, and one action, in that order. A second call could lock a different action first in sort order while the first call already holds a later action. Both could hold the execution only `FOR SHARE`, which is compatible, and then deadlock on the actions.

The function denies the second call in the same transaction. That is database state, not a comment. See the proposed transaction marker in `RESTRICTED_DECISION_WRITER_FUNCTION.md`. A batch function that locks every parent in sorted order inside one call is a later API. It is not the B2 shape. B2 is one decision per transaction.

## Deadlock and retry

This design does not claim that every deadlock is impossible. A future writer that locks an action before its execution still deadlocks with a reader that holds the execution and waits for the action. Activation still locks shipments before a new execution exists. The forbidden orders stay forbidden.

On `40P01` the database aborts one transaction. Locks and the uncommitted decision disappear. The application retries the whole request, at most three times, with the same idempotency key, in a new transaction. It does not retry inside the function. A committed transaction is not retried as a second insert. The existing command unique key returns the stored result.

Fail closed: any deny, version conflict, or pin mismatch rolls the transaction back. The billing reader does not commit a financial write from a decision read that happened before its locks returned.
