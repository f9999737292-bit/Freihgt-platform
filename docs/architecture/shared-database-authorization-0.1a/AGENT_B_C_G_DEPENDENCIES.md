# Agent B / C / G dependency review

Canonical review package definitions (scope, evidence, blockers) live in  
`CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md`. This file preserves compatibility notes.

Verified references (Controller alignment stage):

| Ref | Value |
| --- | --- |
| main | `5b157876ca0df226d45b078c2774af890c5d1261` |
| PR432 | draft OPEN head `591f4d6943b28d8e9174213ed23ed21a8e6d9ad2` |
| PR435 | draft OPEN head `f3caccb03d3f4dd7febf7e265318ab20c51eb8dd` |

## Agent B — Document Write Grant compatibility

| Topic | Status / ask |
| --- | --- |
| Reusable grant semantics | JWT + spend/idempotency reusable as **Document profile transport**; DB-owned grant is the shared model |
| Reusable issuer contract | WriteAuthority issuer remains Document trusted issuer; not universal issuer |
| Reusable ownership checks | PR429 ownership stays Document-specific; ownership ≠ actor authorization alone |
| Reusable replay protection | `write_grant_spent` / idempotency inform shared spend design |
| Existing txn boundaries | Preserve Document txn + spend atomicity |
| GRANT-018 | OPEN |
| GRANT-019 | PARTIAL |
| GRANT-020 | OPEN |
| Incompatible assumptions | Document GUC/`SET LOCAL ROLE` must **not** be generalized as shared authority |
| Auto-expand Document grant | **FORBIDDEN** (`AUTH-C004`, AUTH-033) |
| Document runtime mints for other services | **FORBIDDEN** |
| Write authority runtime activation | **FORBIDDEN** in this stage |

Review package id: `AGENT_B_DOCUMENT_GRANT_COMPATIBILITY_REVIEW`.

## Agent C — Decision Writer (PR432)

| Item | Handling |
| --- | --- |
| PR432 head | `591f4d69…` (Controller reference; Agent C may resync separately — **do not touch C worktree**) |
| C-001..007 | Published in PR432 `CONTROLLER_DECISIONS_C_001_C_007.md` |
| C-008..011 | **Controller-confirmed future gates**; **not published** in PR432 decision file |
| J-DWL-MED-001/002 | Published in PR432 `CANONICAL_FINDINGS_REGISTER.md` |
| J-DWL-R2-MED-001..003 | Exact ID strings **not found** in repository → `UNVERIFIED_REFERENCE`; topics retained as gates (SAVEPOINT, restricted owner, action-bound idempotency) |
| How shared grant proves DW op | `operation` + `object_scope` + `actor` + post-lock validation inside writer txn |
| Locked row match = actor authority | **NO** |
| Implement writer function | **NO** in this stage |

Review package id: `AGENT_C_DECISION_WRITER_AUTHORITY_COMPATIBILITY_REVIEW`.

## Agent G — Billing B1A (PR435)

| Item | Handling |
| --- | --- |
| PR435 head | `f3caccb0…` |
| Q-XS-01..11 | Family-scoped PROFILE_BILLING_CROSS_SCHEMA_READ — no broad SELECT |
| Dedicated Billing Authority Owner | Identity matrix; AUTH-C005 |
| Separate Outbox Worker Login | PROFILE_OUTBOX_SYSTEM_WORKER; AUTH-032 |
| Outbox process isolation | Required (B1C) |
| B1B-1 | Independent predicate remediation (`AUTH-C010`) |
| B1B-2 | Dedicated identity foundation |
| B1B-3 | Shared grant dependency after AUTH-0.2* |
| EXECUTE grants | Blocked until residuals closed (`AUTH-C009`) |

Review package id: `AGENT_G_BILLING_AUTHORITY_COMPATIBILITY_REVIEW`.

## Agent J

Review package id: `AGENT_J_SHARED_TRUSTED_AUTHORITY_SECURITY_REVIEW` — see Controller gates file.  
`INDEPENDENT_J_ACCEPTANCE_REQUIRED_BEFORE_IMPLEMENTATION` (`AUTH-C011`).
