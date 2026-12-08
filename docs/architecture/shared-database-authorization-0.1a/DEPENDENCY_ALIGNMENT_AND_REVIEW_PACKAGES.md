# Dependency alignment and targeted review packages (R1)

## Reference baseline (no resync)

| Ref | Value |
| --- | --- |
| PR436 previous HEAD | `5f7dc74f6eac89b94e6172eaa69043d9363197f0` |
| PR435 PREVIOUS_REFERENCE | `f3caccb03d3f4dd7febf7e265318ab20c51eb8dd` |
| PR435 REVIEWED_REFERENCE | `229e75e86300b646b70212609ab4238ec26e6889` |
| Seven B1A docs byte-identical across those commits | YES |
| PREVIOUS_MAIN | `5f777a1d01b91a563bd162c6b5df305113858dc1` |
| CURRENT_MAIN | `3526c788ce0087a02b6f3dd6307e81e5b202a6d1` (PR437 merge; H acceptance pending) |
| Migration / E2E pin | `000108` / `108` |

## B1B-1 independence

| Field | Value |
| --- | --- |
| B1B1_BLOCKED_BY_SHARED_GRANT | NO |
| B1B1_IMPLEMENTATION_AUTHORIZED | NO |

Proposed four repository source files (Agent G; remediation not executed here):

1. `services/billing-register-service/internal/repository/billing_register_repository.go` — GetByID, GetDetail, sumItemTotals, listPackages/Invoices/Acts/VAT/UPDs  
2. `services/billing-register-service/internal/repository/billing_register_mutations_repository.go` — sumItemTotalsTx  
3. `services/billing-register-service/internal/repository/billing_settlement_link_repository.go` — recalculateRegisterTotalsTx  
4. `services/billing-register-service/internal/repository/freight_settlement_repository.go` — existingItem; includeSettlementInRegisterTx sums  

Require tenant, company (list paths), and parent-object binding. Interface/test doubles exposing unscoped GetByID/GetDetail must not remain callable after a future B1B-1 task.

## Idempotency stores (four independent)

1. Billing settlement idempotency  
2. Shipment execution command idempotency  
3. Document grant spend  
4. Future scoped grant consumption  

Request binding required; unique key alone is insufficient for all replay scenarios.

## Document external effects

PostgreSQL transaction rollback does **not** prove object-storage mutation rollback. Document profile must retain separate recovery/idempotency for external object effects (Agent B).

## AGENT_C_REVIEW_PACKAGE (post-remediation)

| Field | Value |
| --- | --- |
| Scope | Confirm lock graph vs DWL; action pin; SAVEPOINT atomicity; NOLOGIN owner; DWL addendum draft |
| Docs | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md`; `DWL_SHARED_GRANT_ADDENDUM_DRAFT.md`; `SERVICE_AUTHORITY_PROFILES.md`; `TRANSACTION_AND_REPLAY_CONTRACT.md`; `CONSOLIDATED_FINDINGS_REGISTER.md` |
| Required decision | Accept or amend shipment grant slot; clear DESIGN_BLOCKER on global order |
| Do not | Edit PR432; implement writer |

## AGENT_G_REVIEW_PACKAGE (post-remediation)

| Field | Value |
| --- | --- |
| Scope | Buyer/carrier scopes; outbox split; EXECUTE-only privileges; billing grant after evidence; B1-036..050 draft; B1B-1 independence |
| Docs | Profiles; identity matrix; lock graph; `BILLING_ACCEPTANCE_SPECS_B1_036_050.md`; findings register |
| Required decision | Accept billing grant slot; confirm Q-XS party scopes |
| Do not | Edit PR435; create roles/grants |

## AGENT_J_REVIEW_PACKAGE

| Field | Value |
| --- | --- |
| Scope | Full R1 remediation package; AUTH-C001..011 still architecture-only; runtime findings remain open |
| Docs | Entire `docs/architecture/shared-database-authorization-0.1a/` |
| Gate | AUTH-C011 before implementation |
