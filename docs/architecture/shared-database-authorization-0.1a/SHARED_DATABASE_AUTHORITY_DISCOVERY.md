# Shared database authorization context — discovery 0.1A

AGENT=A  
STAGE=BINTRANS-SHARED-DATABASE-AUTHORIZATION-CONTEXT-0.1A  
PR436_PREVIOUS_HEAD=`5f7dc74f6eac89b94e6172eaa69043d9363197f0`  
CURRENT_ORIGIN_MAIN=`3526c788ce0087a02b6f3dd6307e81e5b202a6d1`  
PREVIOUS_MAIN=`5f777a1d01b91a563bd162c6b5df305113858dc1`  
STALE_BASE=YES_EXPECTED (PR436 still based on older main; no resync this stage)  
PR435_REVIEWED=`229e75e86300b646b70212609ab4238ec26e6889`  
MIGRATION_HEAD=000108  
E2E_SCHEMA_PIN=108  
DOCS_ONLY=YES  
IMPLEMENTATION_AUTHORIZED=NO  
RUNTIME_ACTIVATION_AUTHORIZED=NO  
WRITE_AUTHORITY_RUNTIME_ENABLED=NO  
INFRASTRUCTURE_INVENTORY=WAITING_FOR_OPERATOR  

## Purpose

Define one minimal shared contract for trusted authorization of protected PostgreSQL operations across Shipment, Billing, and Documents. Prevent three incompatible mechanisms. Reuse proven runtime pieces where their fitness is demonstrated in source, not only in aspirational docs.

## Non-goals

- No product code, migrations, roles, secrets, grants, or PRs.
- No reservation of migration numbers.
- No activation of write authority, financial protected flow, Autopilot, staging, or production.
- No claim that Document Write Grant already authorizes Billing or Decision Writer SQL.

## Accepted controller constraints

| Constraint | Value |
| --- | --- |
| `ARGUMENT_IDENTITY_RESIDUAL_ACCEPTED` | NO |
| `CALLER_SETTABLE_GUC_AS_AUTHORITY_ACCEPTED` | NO |
| `SERVICE_LOGIN_ALONE_PROVES_ACTOR_AUTHORITY` | NO |
| Trusted DB superuser / migration owner | Outside the runtime trust boundary unless an independent control exists |

## Recommendation summary

**Architecture direction accepted:** `OPTION_B` — database-owned scoped grant (`AUTH-C001`), for architecture review only.  
`IMPLEMENTATION_AUTHORIZED=NO`. `RUNTIME_ACTIVATION_AUTHORIZED=NO`.

**Reuse:** Document WriteAuthorityGrant.v1 crypto/claims and the `write_grant_spent` / idempotency ledger patterns are the approved *application-edge* precedent (`OPTION_A` transport / Document profile). They are not automatically sufficient as the sole database boundary for Decision Writer or Billing protected SQL (`AUTH-C004`).

**Reject as primary shared model:**

- Pure `OPTION_A` alone for DB-enforced writers (forgery/TOCTOU and direct SQL remain).
- Pure `OPTION_C` session binding alone (pool reuse and SET ROLE confused-deputy risk).
- Claiming current SECURITY DEFINER argument-checked functions as a closed tenant boundary while `ARGUMENT_IDENTITY_RESIDUAL` remains open (`AUTH-C007`).

## Package index

| Document | Content |
| --- | --- |
| `EXISTING_AUTHORITY_INVENTORY.md` | Runtime inventory |
| `AUTHORITY_THREAT_MODEL.md` | Actors and residuals |
| `SCOPED_GRANT_ARCHITECTURE.md` | OPTION_B design |
| `SERVICE_AUTHORITY_PROFILES.md` | Shipment / Billing / Document / Outbox profiles |
| `TRANSACTION_AND_REPLAY_CONTRACT.md` | Txn, TOCTOU, locks |
| `IDENTITY_AND_PRIVILEGE_MATRIX.md` | Future dedicated identities |
| `AGENT_B_C_G_DEPENDENCIES.md` | PR429 / PR432 / PR435 |
| `IMPLEMENTATION_AND_ROLLBACK_PLAN.md` | Staged decomposition |
| `AUTHORITY_ACCEPTANCE_MATRIX.md` | AUTH-001..035 |
| `CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md` | AUTH-C001..011, review packages, blockers |
| `CONSOLIDATED_FINDINGS_REGISTER.md` | C/G SDA findings + B preservation |
| `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` | Lock order / inversions |
| `DWL_SHARED_GRANT_ADDENDUM_DRAFT.md` | DWL module draft |
| `BILLING_ACCEPTANCE_SPECS_B1_036_050.md` | B1-036..050 draft |
| `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md` | C/G/J packages; B1B-1 |

## Controller decisions recorded

See `CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md` and R1 findings register.  
Canonical J-DWL-R2 mapping from Agent C report. Global lock order **not** accepted pending C+G.

## Status

`ARCHITECTURE_DIRECTION_ACCEPTED=YES`  
`DESIGN_REMEDIATION_R1=LOCAL`  
`DESIGN_REMEDIATION_R2=LOCAL`  
`GLOBAL_LOCK_ORDER_ACCEPTED=NO_PENDING_C_G_J`  
`READY_FOR_IMPLEMENTATION=NO`  
`READY_FOR_RUNTIME_ACTIVATION=NO`  
`READY_FOR_CONTROLLER_PUBLICATION=` pending C/G confirm R2 then Controller push GO  
`READY_FOR_J_REVIEW=` after publication GO (AUTH-C011)  
`PR437_CONTROLLER_ACCEPTED=YES`  
