# Shared database authorization context — discovery 0.1A

AGENT=A  
STAGE=BINTRANS-SHARED-DATABASE-AUTHORIZATION-CONTEXT-0.1A  
BASE_SHA=`5b157876ca0df226d45b078c2774af890c5d1261`  
CURRENT_ORIGIN_MAIN=`5b157876ca0df226d45b078c2774af890c5d1261`  
STALE_BASE=NO  
NOTE_LOCAL_MAIN_REF=`0bc59b420cb9626d9a5b33ee49e0f41739d66b0f` is a local `main` ref only (not `origin/main`); ignored for baseline  
MIGRATION_HEAD=000108  
E2E_SCHEMA_PIN=108  
DOCS_ONLY=YES  
IMPLEMENTATION_AUTHORIZED=NO  
WRITE_AUTHORITY_RUNTIME_ENABLED=NO  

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

## Controller decisions recorded

See `CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md` for AUTH-C001..AUTH-C011, C-008..C-011 future gates, and J-DWL-R2-MED verification (`UNVERIFIED_REFERENCE` for exact R2 ID strings on PR432).

Reference heads verified: PR432 `591f4d69…`, PR435 `f3caccb0…`, main `5b157876…`.

## Status

`ARCHITECTURE_DIRECTION_ACCEPTED=YES`  
`READY_FOR_IMPLEMENTATION=NO`  
`READY_FOR_RUNTIME_ACTIVATION=NO`  
`READY_FOR_DEPENDENCY_REVIEWS=YES` (after Draft PR publication)  
`READY_FOR_J_REVIEW=YES` (after Draft PR publication; AUTH-C011)  
