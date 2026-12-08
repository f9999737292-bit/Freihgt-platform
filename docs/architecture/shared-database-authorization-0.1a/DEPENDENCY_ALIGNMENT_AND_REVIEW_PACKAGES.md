# Dependency alignment and review packages (R2)

## Same HEAD for C and G

| Field | Value |
| --- | --- |
| R2 review HEAD | **This branch’s local R2 commit** (see report `LOCAL_FINAL_HEAD`) |
| Do not review | Stale R1 `3d3d302b` alone after R2 lands; remote `5f7dc74f` without R2 |
| SAME_R2_HEAD_FOR_BOTH_REVIEWS | YES (required) |

## Reference baseline (no resync)

| Ref | Value |
| --- | --- |
| R1 local | `3d3d302b…` |
| Remote PR436 | `5f7dc74f…` |
| CURRENT_MAIN | `3526c788…` |
| PR437 | Merged; **Controller accepted** |
| PR435 REVIEWED | `229e75e8…` |
| Migration / E2E | `000108` / `108` |

## Canonical DWL findings (C-SDA-LOW-002 remediation)

**STALE_UNVERIFIED_REFERENCE_REMOVED=YES** for Agent C package wording.

| ID | Canonical | Evidence |
| --- | --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK | Original J R2 reviewer report @ `27f6c12c` (Agent C); Controller/C confirmation |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER | Same |
| J-DWL-R2-MED-003 | ACTION_BINDING | Same |
| J-DWL-R2-LOW-001 | MARKER_RETENTION | Same |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY | Same |

Distinguish: original reviewer evidence ≠ repository-published C-DWL text ≠ Controller confirmation. Do not invent missing repo paths for R2 ID strings.

`J-B1A-MED-003=OPEN`.

## Preserved decisions

Action pin; NOLOGIN wording; buyer/carrier; outbox claim/per-message; outbox process isolation; cross-schema SELECT deny; EXECUTE-only; 000108 EXECUTE deny; document non-expansion; four idempotency stores; object-storage boundary; B1B-1 independence (`B1B1_BLOCKED_BY_SHARED_GRANT=NO`, `B1B1_IMPLEMENTATION_AUTHORIZED=NO`).

## AGENT_C_REVIEW_PACKAGE (R2)

| Field | Value |
| --- | --- |
| Scope | Register conflict retry; evidence-before-grant; marker+bidirectional SAVEPOINT; clock/linearization; privilege DML denial; cleanup; lock graph I1–I5 + include/close |
| Docs | Lock graph; DWL addendum; txn/replay; identity matrix; findings register; this file |
| HEAD | Local R2 final HEAD |
| Gate | Do not treat GLOBAL_LOCK_ORDER as accepted |

## AGENT_G_REVIEW_PACKAGE (R2)

| Field | Value |
| --- | --- |
| Scope | Same lock graph version as C; include-in-register vs close; billing grant after evidence; cleanup vs active; buyer/carrier + EXECUTE-only unchanged |
| Docs | Same R2 package |
| HEAD | **Identical** local R2 final HEAD |
| Gate | Confirm or amend register conflict DESIGN_BLOCKER |

## AGENT_J_REVIEW_PACKAGE

After Controller publication GO; AUTH-C011; full `shared-database-authorization-0.1a/` at published R2 HEAD.
