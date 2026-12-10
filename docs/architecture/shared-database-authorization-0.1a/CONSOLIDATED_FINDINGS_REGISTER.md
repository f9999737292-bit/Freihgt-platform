# Consolidated findings register (R3.1)

STAGE=`BINTRANS-SHARED-DATABASE-AUTHORIZATION-0.1A-R3.1-DOCUMENTATION-FINALIZATION`
PREVIOUS_LOCAL_HEAD (R3)=`c34a094cfa74aafc0cb86b9792a7cf92dcf23d7d`
CURRENT_MAIN=`81790d2d07d581480c88ab3dbfdb1afb656ed3a7`
PR435_MERGED=YES · PR440_MERGED=YES
`CONSOLIDATED_FINDINGS_TOTAL=23`

Breakdown: prior **21** canonical entries preserved
\+ **G-SDA-LOW-003** + **G-SDA-LOW-004** (R3.1 two).

Status vocabulary: `DESIGN_ACCEPTED` / `DESIGN_REMEDIATED_PENDING_REVIEW` / `IMPLEMENTATION_GATE` / `RUNTIME_PROOF_REQUIRED` ≠ `RUNTIME_PROVEN`.
**RUNTIME_FINDINGS_CLOSED=NO.**

## Agent B preservation

DOCUMENT_PROFILE_ONLY; non-expansion; ownership ≠ actor; write_grant_spent ≠ shared grant; DIRECT_SQL residual open; GRANT-018 OPEN / 019 PARTIAL / 020 OPEN; object-storage ≠ SQL txn.

## Prior nine (preserved remediations)

| FINDING_ID | DESIGN_REMEDIATION | SOURCE_DOCUMENT | REVIEW_STATUS | RUNTIME_PROOF_REQUIRED | REMAINING_BLOCKER |
| --- | --- | --- | --- | --- | --- |
| C-SDA-MED-001 | Lock graph; grant after domain locks | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` | DESIGN_REMEDIATION_PREPARED | YES | Global order unaccepted |
| C-SDA-MED-002 | Action pin in shipment profile | `SERVICE_AUTHORITY_PROFILES.md` | DESIGN_REMEDIATION_PREPARED | YES | Runtime pin tests |
| C-SDA-MED-003 | Bidirectional SAVEPOINT tuple | `DWL_SHARED_GRANT_ADDENDUM_DRAFT.md` | DESIGN_REMEDIATION_PREPARED | YES | C-DWL-032/053; AUTH-029/040 NOT_RUN |
| C-SDA-LOW-001 | Dedicated NOLOGIN ≠ freight_migrations | `IDENTITY_AND_PRIVILEGE_MATRIX.md` | DESIGN_REMEDIATION_PREPARED | YES | Privilege migration |
| G-SDA-MED-001 | Buyer/carrier scopes | `SERVICE_AUTHORITY_PROFILES.md` | DESIGN_REMEDIATION_PREPARED | YES | B1-046 |
| G-SDA-MED-002 | Outbox claim vs per-message | Profiles | DESIGN_REMEDIATION_PREPARED | YES | B1C |
| G-SDA-MED-003 | EXECUTE-only; no cross-schema SELECT | Identity matrix | DESIGN_REMEDIATION_PREPARED | YES | Privilege probes |
| G-SDA-MED-004 | Billing grant after evidence; I1–I5 | Lock graph | DESIGN_REMEDIATION_PREPARED | YES | C/G acceptance |
| G-SDA-LOW-001 | PR435 byte-identity `229e75e8` | Controller gates / deps | DESIGN_REMEDIATION_PREPARED | NO | — |

ORIGINAL_EVIDENCE for the nine: Agent C/G reports on PR436 `5f7dc74f` / local R1 `3d3d302b` as previously registered.

## C-SDA-MED-004 — Expiry clock / linearization

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C R1: expiry recheck specified but time source unspecified |
| DESIGN_REMEDIATION | `clock_timestamp()` for expiry/revocation; preserved in R3 |
| SOURCE_DOCUMENT | `TRANSACTION_AND_REPLAY_CONTRACT.md` |
| REVIEW_STATUS | DESIGN_REMEDIATION_PREPARED |
| RUNTIME_PROOF_REQUIRED | YES |
| REMAINING_BLOCKER | Race not proven |

## C-SDA-MED-005 — Include-in-register / Alternative A

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C: authority-first NEW_REGISTER + conflict wait under execution cycles with close |
| DESIGN_REMEDIATION | **Controller Alternative A**: natural key `(tenant_id, register_number)`; resolve/insert/unique-wait **before** execution; known-register continuation; full rollback on authority deny after INSERT; no reservation table/advisory locks; no ON CONFLICT as wait elimination |
| SOURCE_DOCUMENT | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` |
| REVIEW_STATUS | **DESIGN_REMEDIATED_PENDING_REVIEW** |
| RUNTIME_PROOF_REQUIRED | YES (PG-R3-01..06) |
| REMAINING_BLOCKER | C/G acceptance; runtime proofs |

## C-SDA-LOW-002 — Traceability / stale UNVERIFIED_REFERENCE

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C R1: stale UNVERIFIED_REFERENCE cell |
| DESIGN_REMEDIATION | Canonical DWL mapping; J-B1A-MED-003 remains OPEN |
| SOURCE_DOCUMENT | `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md` |
| REVIEW_STATUS | DESIGN_REMEDIATION_PREPARED |
| RUNTIME_PROOF_REQUIRED | NO |
| REMAINING_BLOCKER | J-B1A-MED-003 OPEN |

## C-SDA-MED-006 — Row-lock privileges (R3)

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C: privilege matrix incomplete for FOR UPDATE / FOR NO KEY UPDATE / FOR SHARE / FOR KEY SHARE |
| DESIGN_REMEDIATION | PG16: SELECT on used columns + UPDATE on ≥1 column per locked table; narrow column only; NOLOGIN definer holds locks; runtime EXECUTE-only; no broad UPDATE; AUTH-043..048 |
| SOURCE_DOCUMENT | `IDENTITY_AND_PRIVILEGE_MATRIX.md` |
| REVIEW_STATUS | **DESIGN_REMEDIATED_PENDING_REVIEW** |
| RUNTIME_PROOF_REQUIRED | YES |
| REMAINING_BLOCKER | No GRANT/REVOKE executed; probes NOT_RUN |

## G-SDA-MED-006 — Register company-match (R3)

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G R2: register number equality ≠ company equality; Billing R2 compatible except register conflict detection |
| DESIGN_REMEDIATION | After register FOR UPDATE, match customer/contractor to server-loaded settlement parties; mismatch denies with no item/spend/reassignment; same Alternative A contract |
| SOURCE_DOCUMENT | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` |
| REVIEW_STATUS | **DESIGN_REMEDIATED_PENDING_REVIEW** |
| RUNTIME_PROOF_REQUIRED | YES (PG-R3-04) |
| REMAINING_BLOCKER | C/G acceptance; runtime |

## G-SDA-LOW-002 — Stale PR435 HEAD citation (R3)

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G: stale `f3caccb0` citation after merge |
| DESIGN_REMEDIATION | Cite accepted feature `97c0b5b3`, merged main `01cc16cc`, byte-identity `229e75e8`; PR435_MERGED=YES |
| SOURCE_DOCUMENT | `CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md` |
| REVIEW_STATUS | **DESIGN_REMEDIATED_PENDING_REVIEW** |
| RUNTIME_PROOF_REQUIRED | NO |
| REMAINING_BLOCKER | None for citation |

## G-SDA-LOW-003 — Ambiguous Alternative A steps 6–8 (R3.1)

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G R3: numbered steps 6–8 ambiguous (items vs company/lifecycle vs execution) |
| DESIGN_REMEDIATION | Unified 10-step order: natural key → unique-wait → register FOR UPDATE → company → lifecycle (DRAFT\|CALCULATED for add-item) → item locks → execution segment → grant → mutation → commit |
| SOURCE_DOCUMENT | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md`; AUTH-038 |
| REVIEW_STATUS | **DESIGN_REMEDIATED_PENDING_REVIEW** (documentation remediated; verification pending) |
| IMPLEMENTATION_GATE | YES |
| RUNTIME_PROOF_REQUIRED | YES (PG-R3-04 semantics preserved; NOT_RUN) |
| REMAINING_BLOCKER | Runtime / J verification |

## G-SDA-LOW-004 — Stale dependency baseline / B1B1 wording (R3.1)

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G R3: dependency package lagged PR435/PR440 merge and B1B1 existence |
| DESIGN_REMEDIATION | `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md` + Controller gates: main `81790d2d`, PR435/PR440 MERGED, `B1B1_IMPLEMENTATION_EXISTS=YES` @ `67792f21…`, publication separately gated, PG acceptance NOT_RUN |
| SOURCE_DOCUMENT | `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md` |
| REVIEW_STATUS | **DESIGN_REMEDIATED_PENDING_REVIEW** |
| RUNTIME_PROOF_REQUIRED | NO |
| REMAINING_BLOCKER | B1B1 publication gate separate |

## C-SDA-MED-006 design confirmation note

Official PostgreSQL 16 SELECT Description verified by Controller **2026-12-10** → design requirement **CONFIRMED**. Status remains design-confirmed / implementation unverified (`IMPLEMENTATION_GATE` + `RUNTIME_PROOF_REQUIRED` for AUTH-043..048). Not runtime-closed.

## Report-only B1A-001..006 (preserved IDs)

| FINDING_ID | STATUS | NOTES |
| --- | --- | --- |
| B1A-001 | REPORT_ONLY_PRESERVED | Not silently discarded; not runtime-closed |
| B1A-002 | REPORT_ONLY_PRESERVED | Same |
| B1A-003 | REPORT_ONLY_PRESERVED | Same |
| B1A-004 | REPORT_ONLY_PRESERVED | Same |
| B1A-005 | REPORT_ONLY_PRESERVED | Same |
| B1A-006 | REPORT_ONLY_PRESERVED | Same |

These remain report-only tracker IDs from Billing B1A review lineage; not re-opened as new SDA MED findings.

## Canonical DWL R2 mapping (preserved)

| ID | Meaning | Evidence class |
| --- | --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK | Original reviewer report via Agent C confirmation |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER | Same |
| J-DWL-R2-MED-003 | ACTION_BINDING | Same |
| J-DWL-R2-LOW-001 | MARKER_RETENTION | Same |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY | Same |

`J-B1A-MED-003=OPEN_CROSS_REFERENCE_PRIMARY_SHIPMENT_COMMAND_AUTHORITY`.
GRANT-018 OPEN; GRANT-019 PARTIAL; GRANT-020 OPEN.
Dedicated service DB identities DOC_ONLY. Outbox separate process. Billing EXECUTE 000108 DENIED.
B1B-1 independence preserved. B1B-3 not ready. Financial runtime OFF. Cleanup activation forbidden.

## Four idempotency stores (preserved; not merged)

1. Settlement idempotency
2. Shipment command idempotency
3. Document write-grant spend
4. Future shared scoped-grant consumption

Shipment atomic tuple: decision marker + scoped grant spend + command idempotency + decision.
Billing atomic tuple: scoped grant spend + financial register/settlement effect.
No SAVEPOINT may leave protected effect without required spend or spend without required effect. Runtime enforcement unproven (AUTH-029, AUTH-040, B1-049 NOT_RUN).
