# Consolidated findings register (R2)

STAGE=`BINTRANS-SHARED-DATABASE-AUTHORIZATION-0.1A-CONSOLIDATED-REMEDIATION-R2`  
PREVIOUS_LOCAL_HEAD (R1)=`3d3d302b2c4a8554e949fbe3f776bb4084bb608c`  
CURRENT_MAIN=`3526c788ce0087a02b6f3dd6307e81e5b202a6d1`  
PR437_CONTROLLER_ACCEPTED=YES  
`CONSOLIDATED_FINDINGS_TOTAL=12` (9 prior C/G SDA + C-SDA-MED-004/005 + C-SDA-LOW-002)  
Status vocabulary: `DESIGN_REMEDIATION_PREPARED` ≠ `DESIGN_ACCEPTED` ≠ `RUNTIME_REMEDIATED` ≠ `RUNTIME_PROVEN`.  
**None of the 12 are RUNTIME_PROVEN. Runtime findings not closed.**

## Agent B preservation

DOCUMENT_PROFILE_ONLY; non-expansion; ownership ≠ actor; write_grant_spent ≠ shared grant; DIRECT_SQL residual open; GRANT-018 OPEN / 019 PARTIAL / 020 OPEN; object-storage ≠ SQL txn.

## Prior nine (preserved remediations)

| FINDING_ID | DESIGN_REMEDIATION | SOURCE_DOCUMENT | REVIEW_STATUS | RUNTIME_PROOF_REQUIRED | REMAINING_BLOCKER |
| --- | --- | --- | --- | --- | --- |
| C-SDA-MED-001 | Lock graph; grant after domain locks | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` | DESIGN_REMEDIATION_PREPARED | YES | Global order unaccepted |
| C-SDA-MED-002 | Action pin in shipment profile | `SERVICE_AUTHORITY_PROFILES.md` | DESIGN_REMEDIATION_PREPARED (C: remediated in design) | YES | Runtime pin tests |
| C-SDA-MED-003 | Bidirectional SAVEPOINT tuple | `DWL_SHARED_GRANT_ADDENDUM_DRAFT.md` | DESIGN_REMEDIATION_PREPARED | YES | C-DWL-032/053 |
| C-SDA-LOW-001 | Dedicated NOLOGIN ≠ freight_migrations | `IDENTITY_AND_PRIVILEGE_MATRIX.md` | DESIGN_REMEDIATION_PREPARED | YES | Privilege migration |
| G-SDA-MED-001 | Buyer/carrier scopes | `SERVICE_AUTHORITY_PROFILES.md` | DESIGN_REMEDIATION_PREPARED | YES | B1-046 |
| G-SDA-MED-002 | Outbox claim vs per-message | Profiles | DESIGN_REMEDIATION_PREPARED | YES | B1C |
| G-SDA-MED-003 | EXECUTE-only; no cross-schema SELECT | Identity matrix | DESIGN_REMEDIATION_PREPARED | YES | Privilege probes |
| G-SDA-MED-004 | Billing grant after evidence; I1–I5 | Lock graph | DESIGN_REMEDIATION_PREPARED | YES | Include/close + C/G |
| G-SDA-LOW-001 | PR435 cite `229e75e8` | Controller gates / deps | DESIGN_REMEDIATION_PREPARED | NO | — |

ORIGINAL_EVIDENCE for the nine: Agent C/G reports on PR436 `5f7dc74f` / local R1 `3d3d302b` as previously registered.

## C-SDA-MED-004 — Expiry clock / linearization

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C R1 review: expiry recheck specified but time source unspecified; `transaction_timestamp()` misses wait-time expiry; linearization point unnamed |
| DESIGN_REMEDIATION | `clock_timestamp()` for expiry/revocation; positions + AUTHORIZATION/PROTECTED_EFFECT linearization points |
| SOURCE_DOCUMENT | `TRANSACTION_AND_REPLAY_CONTRACT.md` |
| SECTION | Expiry and time source |
| REVIEW_STATUS | DESIGN_REMEDIATION_PREPARED |
| RUNTIME_PROOF_REQUIRED | YES |
| REMAINING_BLOCKER | Race not proven |

## C-SDA-MED-005 — Include-in-register conflict retry

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C R1: R1 graph omitted PR432 `GLOBAL_TRANSACTION_LOCK_ORDER.md` conflict ROLLBACK+retry; ON CONFLICT UPDATE after execution cycles with close |
| DESIGN_REMEDIATION | KNOWN/NEW/CONFLICT paths; register-first on retry; ON CONFLICT UPDATE not auto-safe; conflict-detection wait DESIGN_BLOCKER |
| SOURCE_DOCUMENT | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` |
| SECTION | Include-in-register paths |
| REVIEW_STATUS | DESIGN_REMEDIATION_PREPARED |
| RUNTIME_PROOF_REQUIRED | YES |
| REMAINING_BLOCKER | Conflict-detection safety DESIGN_BLOCKER; global order unaccepted |

## C-SDA-LOW-002 — Traceability / stale UNVERIFIED_REFERENCE

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C R1: Agent C review package still had stale UNVERIFIED_REFERENCE cell despite canonical R2 mapping recorded |
| DESIGN_REMEDIATION | Replace with canonical mapping; distinguish original J report / repo / Controller confirmation |
| SOURCE_DOCUMENT | `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md` |
| SECTION | Canonical DWL findings |
| REVIEW_STATUS | DESIGN_REMEDIATION_PREPARED |
| RUNTIME_PROOF_REQUIRED | NO |
| REMAINING_BLOCKER | None for wording; J-B1A-MED-003 remains OPEN |

## Canonical DWL R2 mapping (preserved)

| ID | Meaning | Evidence class |
| --- | --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK | Original reviewer report (Agent J R2 @ `27f6c12c`) via Agent C confirmation; not a git-searchable string |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER | Same |
| J-DWL-R2-MED-003 | ACTION_BINDING | Same |
| J-DWL-R2-LOW-001 | MARKER_RETENTION | Same |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY | Same |

Repository-published: PR432/main DWL docs use related C-DWL / J-DWL-MED ids; R2 ID strings may be absent from git.  
Controller confirmation: retained via Agent C + this register.  
`J-B1A-MED-003=OPEN_CROSS_REFERENCE_PRIMARY_SHIPMENT_COMMAND_AUTHORITY`.
