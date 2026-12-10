# Controller decisions and implementation gates

STAGE=`BINTRANS-SHARED-DATABASE-AUTHORIZATION-CONTEXT-0.1A-CONTROLLER-ALIGNMENT-PUBLICATION`
AGENT=A
BASE_SHA=`5b157876ca0df226d45b078c2774af890c5d1261`
PREVIOUS_LOCAL_HEAD=`86f497672d0c34fdd01b24b5ce47f1337673b133`
DISCOVERY_ACCEPTED=YES

## Acceptance status vocabulary

| Status | Meaning |
| --- | --- |
| `ARCHITECTURE_DIRECTION_ACCEPTED` | Controller accepts design direction for review |
| `IMPLEMENTATION_AUTHORIZED` | **NO** — code/SQL/roles not authorized |
| `RUNTIME_ACTIVATION_AUTHORIZED` | **NO** — no runtime write/financial activation |

`CONTROLLER_DECISION=OPTION_B_ACCEPTED_FOR_ARCHITECTURE_REVIEW_ONLY`

## Reference heads

| Reference | Value | Notes |
| --- | --- | --- |
| PR436 remediation base (remote) | `5f7dc74f6eac89b94e6172eaa69043d9363197f0` | Published Draft PR HEAD |
| Local R2 HEAD | `5360263b963787ff712a7c9c8159090a893f1447` | Accepted local remediation |
| Reviewed R3.1 HEAD | `b826039399303ee22b697fe4c79113f1c7a641cc` | J accepted with implementation gates |
| `origin/main` (R3.2 aligned) | `81790d2d07d581480c88ab3dbfdb1afb656ed3a7` | PR440 merge; MAIN_CI 48583865874 attempt 2 SUCCESS 76/76 |
| PR440_MERGED | YES | CI optimizer-chain disposable Postgres |
| R3.2 controlled alignment | Ordinary merge of main into feature | Push/undraft/main-merge **NOT** performed |
| IMPLEMENTATION_AUTHORIZED | **NO** | Documentation acceptance ≠ runtime GO |
| Historical review main (Agent G R2) | `3526c788ce0087a02b6f3dd6307e81e5b202a6d1` | Pre-PR435 merge review context |
| PR435 PREVIOUS_REFERENCE | `f3caccb03d3f4dd7febf7e265318ab20c51eb8dd` | Historical superseded citation only |
| PR435 ACCEPTED_FEATURE_REFERENCE | `97c0b5b3b96b506985a87c76f7c19cd4f40bee8d` | **Current accepted feature head (G-SDA-LOW-002)** |
| PR435 MERGED_MAIN_REFERENCE | `01cc16cc111d6974061a79493b0be59181f36991` | Merge commit on main |
| PR435 BYTE_IDENTITY_REFERENCE | `229e75e86300b646b70212609ab4238ec26e6889` | Seven B1A docs byte-identical where applicable |
| PR435_MERGED | YES | Do not cite as OPEN DRAFT |
| B1B1_LOCAL_HEAD (independent) | `67792f2120f51df3dcd1147572e0f541c223ab5b` | Not modified; `B1B1_IMPLEMENTATION_EXISTS=YES`; publication separately gated |
| PostgreSQL 16 official lock privilege check | Controller PASS 2026-12-10 | https://www.postgresql.org/docs/16/sql-select.html Description — SELECT + UPDATE≥1 column for FOR UPDATE / NO KEY UPDATE / SHARE / KEY SHARE |
| Migration head | `000108` | Unchanged |
| E2E schema pin | `108` | Unchanged |
| Resync / publication of PR436 | Controlled local merge only; **push/undraft/main-merge NO** | Waiting Controller publication GO |

## AUTH-C001..AUTH-C011 (Controller architecture decisions)

| ID | Decision | Gate effect |
| --- | --- | --- |
| AUTH-C001 | `OPTION_B_DATABASE_OWNED_SCOPED_GRANT_ACCEPTED_FOR_ARCHITECTURE_REVIEW` | Shared model for architecture review only |
| AUTH-C002 | `RUNTIME_CONSUMER_CANNOT_MINT_OR_EXPAND_GRANTS` | Consumer ACL forbid create/expand/reset |
| AUTH-C003 | `TENANT_COMPANY_ACTOR_OPERATION_OBJECT_BINDING_REQUIRED` | All five bindings mandatory on grants |
| AUTH-C004 | `DOCUMENT_GRANT_NON_EXPANSION` | Document Write Grant = Document profile only |
| AUTH-C005 | `DEDICATED_BILLING_SHIPMENT_OUTBOX_IDENTITIES_REQUIRED` | No shared freight fallback for protected ops |
| AUTH-C006 | `TRANSACTION_BOUND_AUTHORIZATION_REQUIRED` | Pre-txn check alone insufficient |
| AUTH-C007 | `ARGUMENT_IDENTITY_RESIDUAL_NOT_ACCEPTED` | Arguments/GUCs/login-alone ≠ actor authority |
| AUTH-C008 | `TRUSTED_ISSUER_BEFORE_DEPENDENT_INTEGRATIONS` | Issuer foundation precedes service writers |
| AUTH-C009 | `NO_BILLING_EXECUTE_UNTIL_RELEVANT_AUTHORITY_RESIDUALS_CLOSED` | No unauthorized EXECUTE |
| AUTH-C010 | `BILLING_B1B1_PREDICATE_REMEDIATION_NOT_BLOCKED_BY_SHARED_GRANT` | B1B-1 independent |
| AUTH-C011 | `INDEPENDENT_J_ACCEPTANCE_REQUIRED_BEFORE_IMPLEMENTATION` | J gate before implementation |

## Agent C decisions C-008..C-011 (Controller-confirmed; not published in PR432)

PR432 at `591f4d69` publishes **`CONTROLLER_DECISIONS_C_001_C_007.md` only**.
**C-008..C-011 are not asserted as published in PR432.**

| ID | Controller confirmation | Publication status |
| --- | --- | --- |
| C-008 | `DEDICATED_NOLOGIN_POD_WRITER_OWNER_REQUIRED` | Controller-external future gate; **not in PR432 decision file** |
| C-009 | `DATABASE_ENFORCED_TRANSACTION_SAFETY_REQUIRED` | Controller-external future gate; **not in PR432 decision file** |
| C-010 | `ACTION_BOUND_IDEMPOTENCY_REQUIRED` | Controller-external future gate; **not in PR432 decision file** |
| C-011 | `CONFUSED_DEPUTY_RESIDUAL_NOT_ACCEPTED` | Controller-external future gate; **not in PR432 decision file** |

### J-DWL-R2-MED canonical mapping (Agent C confirmed)

Mapping source: Agent C DWL compatibility report citing Agent J R2 on `27f6c12c` (exact R2 ID strings still absent from git search).

| ID | Canonical meaning |
| --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER |
| J-DWL-R2-MED-003 | ACTION_BINDING |
| J-DWL-R2-LOW-001 | MARKER_RETENTION |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY |

Do not swap with `J-DWL-MED-001/002` (revocation / multi-row). `J-B1A-MED-003` remains open.

R1 design remediation: `CONSOLIDATED_FINDINGS_REGISTER.md`, lock graph, profiles, DWL addendum draft.

## Document Grant non-expansion (AUTH-C004)

| Field | Value |
| --- | --- |
| `DOCUMENT_WRITE_GRANT_REUSE` | `DOCUMENT_PROFILE_ONLY` |
| GRANT-018 | OPEN |
| GRANT-019 | PARTIAL |
| GRANT-020 | OPEN |
| Auto-expand to Billing/Shipment | FORBIDDEN |
| Document runtime issues grants for other services | FORBIDDEN |
| Ownership evidence alone = actor authorization | NO |

## Trusted issuer design gate (architecture; not implemented)

| Element | Design requirement |
| --- | --- |
| TRUSTED_ISSUER_IDENTITY | Dedicated issuer principal/path; not shipment/billing/document runtime consumers |
| ISSUER_AUTHENTICATION_SOURCE | Gateway/Identity verified session or equivalent server-side attestation |
| AUTHORITATIVE_MEMBERSHIP_SOURCE | Identity/company membership services — **not** caller-supplied tenant/company/actor IDs alone |
| GRANT_CREATION_AUTHORITY | Issuer-only INSERT into grant storage |
| GRANT_STORAGE_OWNER | Restricted NOLOGIN owner (migration-controlled) |
| RUNTIME_CONSUMER_PRIVILEGES | Validate/consume only; no mint/expand/revoke-delete |
| GRANT_REVOCATION_AUTHORITY | Issuer or dedicated revoke path; not runtime consumer |
| ISSUER_COMPROMISE_BOUNDARY | Compromised issuer can mint until keys/credentials rotated; consumers still cannot forge DB rows without issuer ACL; does not protect against DB superuser |

**Implementation blocker retained:** a fully proven trusted issuer boundary with separated credentials does not yet exist on main. Document WriteAuthority issuers are a Document-profile precedent, not the shared multi-service issuer.

## Transaction / replay requirements (confirmed design; unproven by tests)

Required: post-lock-wait revalidation; expiry after lock wait; revocation concurrency; atomic consume+effect; txn rollback; SAVEPOINT rollback safety; idempotent replay; unknown outcome handling; deadlock retry; pool reuse without ambient authority.

Not accepted as sufficient: single pre-transaction check; session GUC as authority.
**Not claimed proven by practical tests in this stage.**

## Identity requirements (docs only)

Confirmed separate future identities: Shipment runtime LOGIN; Billing runtime LOGIN; Billing outbox worker LOGIN; Document runtime; Trusted grant issuer; Restricted POD writer NOLOGIN owner; Restricted Billing Authority NOLOGIN owner; Migration administrator.
Rules: minimal privileges; forbidden SUPERUSER/BYPASSRLS/unauthorized SET ROLE; no shared freight fallback; credential + pool + process isolation. **No roles created.**

## Billing compatibility (PR435 ACCEPTED_FEATURE `97c0b5b3`; merged `01cc16cc`; byte-identity `229e75e8`)

| Track | Shared-grant stance |
| --- | --- |
| B1B-1 predicate remediation | Independent (AUTH-C010); `B1B1_IMPLEMENTATION_EXISTS=YES` @ `67792f21…`; alignment/publication separately gated; PG acceptance NOT_RUN; ≠ merged production claim |
| B1B-2 dedicated identity foundation | Required (AUTH-C005) |
| B1B-3 shared grant dependency | **Blocked** pending architecture + runtime proof; `B1B3_READY=NO` |
| B1C outbox isolation | Required; claim vs per-message authority split; separate process + credential (two pools insufficient) |
| Q-XS-01..11 | Family-scoped; buyer/carrier scopes; EXECUTE-only; no 000108 EXECUTE |

PR435 not modified. Prior Billing findings remain open. See `BILLING_ACCEPTANCE_SPECS_B1_036_050.md` (draft only).
R3 Alternative A + company-match: `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md`.

## Proposed implementation sequence (names only; not started)

| Stage | Scope | Dependencies / gates |
| --- | --- | --- |
| AUTH-0.1B | Independent architecture acceptance + B/C/G/J reviews | This publication; AUTH-C011 |
| AUTH-0.2A | Trusted issuer foundation | AUTH-0.1B PASS; AUTH-C008 |
| AUTH-0.2B | Scoped grant storage and validation | AUTH-0.2A |
| AUTH-0.2C | Transaction, replay, revocation safety | AUTH-0.2B; SAVEPOINT/idempotency gates |
| AUTH-0.3A | Dedicated database identities | AUTH-0.2C; AUTH-C005 |
| AUTH-0.3B | Shipment restricted decision writer integration | AUTH-0.3A; C-001..011 gates; Agent C review |
| AUTH-0.3C | Billing restricted authority integration | AUTH-0.3A; AUTH-C009; Agent G; B1B-3 |
| AUTH-0.3D | Document profile compatibility | AUTH-0.2B+; Agent B; GRANT-018/019/020 plan |
| AUTH-0.4A | Cross-service security acceptance | AUTH-0.3* |
| AUTH-0.4B | Controlled inactive runtime integration | AUTH-0.4A; still no financial activation without separate GO |

No migration numbers reserved. No implementation dates.

## Open implementation blockers

1. Trusted issuer boundary not runtime-proven on main.
2. Dedicated Billing/Shipment/Outbox LOGINs not created.
3. GRANT-018 OPEN; GRANT-019 PARTIAL; GRANT-020 OPEN.
4. ARGUMENT_IDENTITY residual open until scoped grant + restricted entrypoints.
5. Billing EXECUTE blocked until residuals closed (AUTH-C009).
6. C-008..011 / J-DWL-R2-MED-* not published inside PR432 (Controller-external).
7. AUTH-001..035 are specifications only — not executed.
8. IMPLEMENTATION_AUTHORIZED=NO; RUNTIME_ACTIVATION_AUTHORIZED=NO.

## Dependency review packages (do not auto-launch agents)

### AGENT_B_DOCUMENT_GRANT_COMPATIBILITY_REVIEW

| Field | Value |
| --- | --- |
| Scope | Document profile reuse vs non-expansion; GRANT-018/019/020; issuer must not become multi-service mint from document_runtime |
| Reference documents | This file; `EXISTING_AUTHORITY_INVENTORY.md`; `SERVICE_AUTHORITY_PROFILES.md` (DOCUMENT_MUTATION); `AGENT_B_C_G_DEPENDENCIES.md` |
| Reference HEAD | Package HEAD on this branch; Document authority baseline main `5b157876` |
| Required decisions | AUTH-C004; AUTH-C002 |
| Open blockers | GRANT-018/019/020 |
| Required evidence | Mapping of WriteAuthorityGrant.v1 + spend ledger to Document profile only |

### AGENT_C_DECISION_WRITER_AUTHORITY_COMPATIBILITY_REVIEW

| Field | Value |
| --- | --- |
| Scope | How OPTION_B binds Decision Writer ops; lock order; post-lock freshness; C-001..011 as gates |
| Reference documents | This file; `TRANSACTION_AND_REPLAY_CONTRACT.md`; `SERVICE_AUTHORITY_PROFILES.md` (SHIPMENT_DECISION_WRITER); PR432 docs at `591f4d69` |
| Reference HEAD | PR432 `591f4d6943b28d8e9174213ed23ed21a8e6d9ad2` |
| Required decisions | AUTH-C001/003/006/007; C-008..011 Controller gates |
| Open blockers | C-008..011 not in PR432 publication; global lock order unaccepted; SAVEPOINT unproven |
| Required evidence | Grant proves actor authority beyond locked-row match; canonical J-DWL-R2 mapping from Agent C/J R2 (not git string search); no PR432 branch edits by Agent A |
| Review HEAD | Local R2 final HEAD (same as Agent G) |

### AGENT_G_BILLING_AUTHORITY_COMPATIBILITY_REVIEW

| Field | Value |
| --- | --- |
| Scope | Q-XS family granularity; B1B-1 independence; B1B-3 dependency; outbox isolation; no broad SELECT/EXECUTE |
| Reference documents | This file; `SERVICE_AUTHORITY_PROFILES.md`; `IDENTITY_AND_PRIVILEGE_MATRIX.md`; PR435 accepted feature `97c0b5b3` / merged `01cc16cc` |
| Reference HEAD | PR435 `97c0b5b3b96b506985a87c76f7c19cd4f40bee8d` (G-SDA-LOW-002 corrected) |
| Required decisions | AUTH-C005/009/010 |
| Open blockers | Billing EXECUTE residual; dedicated identities DOC_ONLY |
| Required evidence | Per-family authority; B1B-1 not blocked |

### AGENT_J_SHARED_TRUSTED_AUTHORITY_SECURITY_REVIEW

| Field | Value |
| --- | --- |
| Scope | OPTION_B threat model; issuer compromise; txn/TOCTOU/SAVEPOINT; acceptance matrix completeness; AUTH-C001..011 |
| Reference documents | Entire `docs/architecture/shared-database-authorization-0.1a/` package |
| Reference HEAD | Published PR HEAD of this branch |
| Required decisions | AUTH-C011 before implementation |
| Open blockers | All listed above |
| Required evidence | Independent audit notes; no implementation GO implied by architecture PASS |

## Architecture acceptance limits

- Architecture review may PASS with Controller decisions recorded.
- That does **not** authorize implementation, migrations, roles, grants, tokens, CI workflow changes, undraft/merge of dependent PRs, staging/production changes, or runtime activation.
