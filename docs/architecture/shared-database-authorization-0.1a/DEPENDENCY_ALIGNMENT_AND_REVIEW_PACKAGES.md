# Dependency alignment and review packages (R3.2)

## Same HEAD for C and G / J

| Field | Value |
| --- | --- |
| Accepted R3 HEAD | `c34a094cfa74aafc0cb86b9792a7cf92dcf23d7d` |
| Reviewed R3.1 HEAD (J) | `b826039399303ee22b697fe4c79113f1c7a641cc` |
| J_FINAL_VERDICT | `R3.1_INDEPENDENT_ARCHITECTURE_DOCUMENTATION_ACCEPTED_WITH_IMPLEMENTATION_GATES` |
| C_R3_REVIEW | `ACCEPTED_WITH_IMPLEMENTATION_GATES` |
| G_R3_REVIEW | `ACCEPTED_WITH_RUNTIME_GATES` |
| Remote PR436 (pre-publish) | `5f7dc74f6eac89b94e6172eaa69043d9363197f0` |
| Local alignment | Ordinary merge of `origin/main` @ `81790d2d` into feature (R3.2); see report `ALIGNMENT_HEAD` / `LOCAL_FINAL_HEAD` |
| G-SDA-LOW-003 / LOW-004 | **CLOSED_DOCUMENTATION** |

## Reference baseline (no resync) — G-SDA-LOW-004

| Ref | Value |
| --- | --- |
| CURRENT_REFERENCE_MAIN | `81790d2d07d581480c88ab3dbfdb1afb656ed3a7` |
| PR440_MERGED | **YES** (merge = current main; CI reliability for optimizer chain) |
| PR435_MERGED | **YES** @ `01cc16cc…`; accepted feature `97c0b5b3…`; byte-identity `229e75e8…` |
| Main delta since R3 (`269c1916`→`81790d2d`) | PR440 only (`.github/workflows/ci.yml` + NLO integration test harness) — **no Shared Authority architecture impact** |
| Migration / E2E | `000108` / `108` |
| Controlled local alignment onto main | **YES** (ordinary merge; no rebase/reset/force-push/publish) |
| STALE_BASE | **NO** after R3.2 merge |

### B1B-1 independence (reconciled with Controller gates)

| Field | Value |
| --- | --- |
| B1B1_LOCAL_HEAD | `67792f2120f51df3dcd1147572e0f541c223ab5b` |
| B1B1_IMPLEMENTATION_EXISTS | **YES** (local implementation preserved; **not** edited here) |
| B1B1_INDEPENDENCE | Preserved (`AUTH-C010`) |
| B1B1 alignment / publication | **Separately gated** — not authorized by this package |
| B1B1 PostgreSQL acceptance | **NOT_RUN** |
| Equate local impl with merged production | **NO** |
| B1B3 | **Not authorized** (`B1B3_READY=NO`) |
| Financial runtime | **OFF** |

Prior wording `B1B1_IMPLEMENTATION_AUTHORIZED=NO` remains the **publication/activation** gate; it does **not** deny that a separate local implementation commit exists.

## Canonical DWL findings (preserved)

| ID | Canonical | Evidence |
| --- | --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK | Original J R2 reviewer report @ `27f6c12c` (Agent C); Controller/C confirmation |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER | Same |
| J-DWL-R2-MED-003 | ACTION_BINDING | Same |
| J-DWL-R2-LOW-001 | MARKER_RETENTION | Same |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY | Same |

`J-B1A-MED-003=OPEN`. GRANT-018 OPEN; GRANT-019 PARTIAL; GRANT-020 OPEN.

## Preserved decisions

Action pin; NOLOGIN wording; buyer/carrier; outbox claim/per-message; outbox process isolation; cross-schema SELECT deny; EXECUTE-only; 000108 EXECUTE deny; document non-expansion; four idempotency stores; object-storage boundary; Alternative A register-first; company-match; unified Alternative A step order (G-SDA-LOW-003); PG16 lock privilege design (C-SDA-MED-006).

`GLOBAL_LOCK_ORDER_ACCEPTED=NO`.

## AGENT_C_REVIEW_PACKAGE

| Field | Value |
| --- | --- |
| Evidence | `ARCHITECTURE_ACCEPTABLE_WITH_GATES` (R3) |
| Scope | Alternative A; privileges; SAVEPOINT; clock; lock graph |
| Gate | Implementation + runtime proofs still required |

## AGENT_G_REVIEW_PACKAGE

| Field | Value |
| --- | --- |
| Evidence | `BILLING_R3_ALTERNATIVE_A_ACCEPTED_RUNTIME_NOT_RUN` |
| Scope | Alternative A; company-match; LOW-003/004 docs; B1B-1 independence |
| Gate | PG-R3-01..06 and Billing runtime NOT_RUN |

## AGENT_J_REVIEW_PACKAGE (R3.1 — concise)

| Field | Value |
| --- | --- |
| Accepted R3 HEAD | `c34a094cfa74aafc0cb86b9792a7cf92dcf23d7d` |
| R3.1 final HEAD | Report `LOCAL_FINAL_HEAD` (parent must be R3) |
| Exact delta | G-SDA-LOW-003 unified Alternative A steps; G-SDA-LOW-004 baseline/B1B1 reconciliation; PG16 official SELECT privilege citation |
| C acceptance | ARCHITECTURE_ACCEPTABLE_WITH_GATES |
| G acceptance | BILLING_R3_ALTERNATIVE_A_ACCEPTED_RUNTIME_NOT_RUN |
| PostgreSQL 16 verification | Controller PASS — https://www.postgresql.org/docs/16/sql-select.html (Description); SELECT + UPDATE≥1 column for FOR UPDATE/NO KEY UPDATE/SHARE/KEY SHARE; date **2026-12-10** |
| Remaining gates | GLOBAL_LOCK_ORDER; SAVEPOINT runtime; PG-R3-01..06; AUTH-029/036..048; B1-049; B1B3; financial OFF; GRANT-018/019/020; J-B1A-MED-003; dedicated identities DOC_ONLY; cleanup inactive; publication GO |
| Publication | **NO** until Controller GO |
