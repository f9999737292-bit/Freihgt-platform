# Five protected write paths

The flag-off path does not call the authority. The notes below are the 0.1B contract. The current code is the entry point and the gap.

Pricing and VAT stay on `CalculateSettlementTotalsDecimal` and `CalculateItemAmounts`. This contract does not change them.

## PATH_1 Settlement create

- Entry: `POST /v1/freight-settlements`.
- Service: `FreightSettlementService.Create`.
- Repository: `FreightSettlementRepository.CreateSettlement` and `withAuditTx`.
- Today the transaction starts inside `CreateSettlement`, after `LoadShipmentContext`, `Admit`, and `SettlementDocumentaryProof`.
- 0.1B: begin the transaction, re-read shipment, commercial buyer, and carrier on that querier, run Recheck, then evaluate documentary proof from the new covered bit.
- Evidence: execution-bound mandatory actions need the full pin contract. Optional and unbound do not set the protected bit.
- Locks: steps 3 through 9 in the lock document. No register. A missing bound context fails closed when the flag is on.
- Mutation: insert into `billing.freight_settlements` only after recheck. Existing idempotency key or existing shipment settlement returns that row and does not insert.
- Commit: `withAuditTx` commit. Deny rolls back.
- Error: unavailable, unknown, mismatch, stale, forbidden billing tenant, or validation. No new row.
- Gap: proof is computed before the transaction, and `LoadShipmentContext` filters `transport.shipments.tenant_id` to the actor tenant.

## PATH_2 Register add item

- Entry: `POST /v1/billing-registers/{id}/items`.
- Service: `BillingRegisterService.AddItem`.
- Repository: `AddItem` or `addItemGuarded`.
- Today a bound shipment starts `withRegisterAuditTx`, locks the register, rechecks, checks `DRAFT` or `CALCULATED`, and inserts. The recheck does not read evidence.
- 0.1B uses the same transaction and the same register lock, then the definer locks and read.
- Shipment status `DOCUMENTS_COMPLETED` or `READY_FOR_BILLING` is re-read on the querier. `GetShipmentStatus` today uses the pool and the actor tenant.
- Mutation: one `billing.billing_register_items` row. A changed register status after the lock denies.
- Idempotency: the unique `(register_id, shipment_id)` constraint conflicts a duplicate. It is not a second charge.
- Flag off: the single pool insert remains.

## PATH_3 Include settlement

- Entry: `POST /v1/billing-registers/{id}/settlements`.
- Service: `BillingRegisterService.IncludeSettlement`.
- Repository: `IncludeSettlement` and `withRegisterAuditTx`.
- Today a bound shipment locks the register first. An already linked settlement returns the item without recheck. A new link rechecks, then inserts.
- 0.1B keeps that return for an already linked row. A new link rechecks on the querier before insert or before linking an existing item.
- Locks: register, then evidence locks. The settlement row is read with `getSettlementByIDTx` on the same transaction.
- Mutation: item insert, register totals, settlement link. Deny rolls all of them back.
- Idempotency: same register returns the existing item.

## PATH_4 Include in register

- Entry: `POST /v1/freight-settlements/{id}/include-in-register`.
- Service: `FreightSettlementService.IncludeInRegister`.
- Repository: `IncludeInRegister` and `withAuditTx`.
- Today an already set `billing_register_id` returns before the transaction. Inside the transaction the settlement is read again. If it is still unlinked, recheck runs, then `includeSettlementInRegisterTx` writes the register link.
- 0.1B runs the definer on that same transaction before the link, using the shipment id from the in-transaction row, not from the pre-transaction detail.
- Locks: evidence locks before the new register insert.
- Idempotency: a link that appears before the write returns the current row.

## PATH_5 Register close

- Entry: `POST /v1/billing-registers/{id}/close`.
- Service: `BillingRegisterService.Close`, which admits the detail's shipment set and stores it with `WithShipmentSet`.
- Repository: `TransitionStatusForActor`.
- Today, when the set is present, the transaction locks the register, returns immediately when status is already `CLOSED`, otherwise checks `PAID`, locks item shipment ids, requires the set to match, rechecks, then updates status.
- 0.1B keeps that membership proof and makes the recheck the definer read for every shipment in the locked set.
- A membership mismatch does not update status.
- Idempotency: a second close of `CLOSED` returns the row.

## Paths that do not create a shipment charge

`SyncPaidFromPaymentObligation`, calculate, approve, mark sent, mark signed, mark paid, closing documents, and empty register create do not insert a new shipment charge. They stay on their current status rules. `DeleteItem` and `RemoveSettlement` remove or unlink. They are not a substitute for the five creates. They are not given the evidence reader in 0.1B.

## Bypass

The repository methods enforce Recheck only when the context carries it. A new handler that calls the repository with a bare context, while the flag is on, skips the reader. The five methods fail closed when the process flag is on and the context has no recheck. That change is specified and not implemented.

On each of the five paths the covered bit is derived again after the locks and replaces `Admission.Covers` from the first Admit. Empty, unknown, and unsupported document statuses deny. `LoadShipmentContext`'s legacy POD query ignores document status. It remains the flag-off proof. It must not satisfy a mandatory protected action. Flag-off behavior, pricing, and VAT stay as they are.

Direct SQL by the shared `freight` login is outside the service. The privilege document is the control for that, and it is not deployed here.
