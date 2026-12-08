# Consolidated findings register (R1)

STAGE=`BINTRANS-SHARED-DATABASE-AUTHORIZATION-0.1A-CONSOLIDATED-REMEDIATION-R1`  
PR436 previous HEAD=`5f7dc74f6eac89b94e6172eaa69043d9363197f0`  
CURRENT_MAIN=`3526c788ce0087a02b6f3dd6307e81e5b202a6d1` (PR437 merge recorded; **H acceptance pending**)  
REFERENCE_PR435_REVIEWED=`229e75e86300b646b70212609ab4238ec26e6889`  
PREVIOUS_PR435_CITATION=`f3caccb03d3f4dd7febf7e265318ab20c51eb8dd`  
`IMPLEMENTATION_AUTHORIZED=NO` · `RUNTIME_FINDINGS_CLOSED=NO`

Identifiers are **preserved**. Design remediation does not close runtime proofs.

## Agent B preservation (no new finding IDs)

| Field | Value |
| --- | --- |
| VERDICT | `DOCUMENT_GRANT_COMPATIBLE_AS_PROFILE_ONLY` |
| DOCUMENT_GRANT_REUSE | `DOCUMENT_PROFILE_ONLY` |
| DOCUMENT_GRANT_NON_EXPANSION | YES |
| OWNERSHIP_PROOF_IS_ACTOR_AUTHORIZATION | NO |
| WRITE_GRANT_SPENT_IS_SHARED_SCOPED_GRANT | NO |
| DIRECT_SQL_AUTHORITY_RESIDUAL_CLOSED | NO |
| GRANT-018 | OPEN |
| GRANT-019 | PARTIAL |
| GRANT-020 | OPEN |
| Document JWT universal grant | FORBIDDEN |
| SQL txn vs object-storage effects | Distinct; SQL rollback ≠ object-storage rollback |

## C-SDA-MED-001 — Grant lock position

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C DWL compatibility review on PR436 `5f7dc74f`: `TRANSACTION_AND_REPLAY_CONTRACT.md` keeps Execution→Revision→Action while allowing either post-domain grant lock or non-blocking snapshot; DWL needs one position |
| RELATED_FINDINGS | G-SDA-MED-004; J-DWL lock/order topics |
| DESIGN_REMEDIATION | Unified inter-service lock graph; grant validation after required domain locks; shipment and billing slots documented separately; **order not finally accepted** until C+G agree |
| SOURCE_DOCUMENT | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` |
| SECTION | Proposed orders; inversion I1–I5 |
| REMAINING_RUNTIME_PROOF | Deadlock/inversion exercises; concurrent grant consumers |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_AS_DESIGN_PENDING_C_G_ACCEPTANCE` |

## C-SDA-MED-002 — Action pin

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C: `PROFILE_SHIPMENT_DECISION_WRITER` object scope lacked `execution_action_id`; grant on revision could cover another action |
| RELATED_FINDINGS | J-DWL-R2-MED-003=`ACTION_BINDING`; C-010 |
| DESIGN_REMEDIATION | Mandatory bindings: execution, revision, action, operation, tenant, company, actor, audience; action verified from locked row; caller-supplied action id is a claim |
| SOURCE_DOCUMENT | `SERVICE_AUTHORITY_PROFILES.md` |
| SECTION | PROFILE_SHIPMENT_DECISION_WRITER |
| REMAINING_RUNTIME_PROOF | Wrong-action grant denied; C-DWL action cases |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_IN_PROFILE_SPEC` |

## C-SDA-MED-003 — SAVEPOINT / atomic effects

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C: spend and decision not tied in one subtransaction; AUTH-029 incomplete for spend+marker+decision co-disappearance |
| RELATED_FINDINGS | J-DWL-R2-MED-001=`SAVEPOINT_MARKER_ROLLBACK`; G notes on autonomous spend |
| DESIGN_REMEDIATION | Single-transaction atomicity for scoped-grant consumption, marker, protected decision/financial effect, and idempotency record; SAVEPOINT rollback frees grant with effect; unknown outcome + retry rules |
| SOURCE_DOCUMENT | `TRANSACTION_AND_REPLAY_CONTRACT.md`; `DWL_SHARED_GRANT_ADDENDUM_DRAFT.md` |
| SECTION | Atomic effects |
| REMAINING_RUNTIME_PROOF | PostgreSQL SAVEPOINT/spend tests; AUTH-029/016; B1-049 |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_AS_CONTRACT_UNPROVEN` |

## C-SDA-LOW-001 — Owner separation wording

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent C/G: identity matrix labeled restricted owners `Migration-owned` while migration administrator is separate; C-008 / B1A-005 require dedicated NOLOGIN ≠ `freight_migrations` |
| RELATED_FINDINGS | J-DWL-R2-MED-002=`FREIGHT_MIGRATIONS_OWNER` |
| DESIGN_REMEDIATION | Dedicated NOLOGIN owners distinct from migration administrator; `freight_migrations` is not proposed restricted-function owner |
| SOURCE_DOCUMENT | `IDENTITY_AND_PRIVILEGE_MATRIX.md` |
| SECTION | Owner rows |
| REMAINING_RUNTIME_PROOF | Role ownership checks after future migration |
| REQUIRES_J_ACCEPTANCE | YES (with privilege list) |
| DESIGN_STATUS | `REMEDIATED_IN_WORDING` |

## G-SDA-MED-001 — Buyer and carrier authority

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G: single exact tenant/company insufficient for Q-XS-01/03 buyer vs carrier paths |
| RELATED_FINDINGS | AUTH-C003; B1-046 proposed |
| DESIGN_REMEDIATION | BUYER_SCOPE / CARRIER_SCOPE / SYSTEM_WORKER_SCOPE; server-owned bindings; caller cannot pick arbitrary party |
| SOURCE_DOCUMENT | `SERVICE_AUTHORITY_PROFILES.md` |
| SECTION | PROFILE_BILLING_CROSS_SCHEMA_READ + Q-XS mapping |
| REMAINING_RUNTIME_PROOF | Per-family path mismatch denies |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_IN_PROFILE_SPEC` |

## G-SDA-MED-002 — Outbox system operation

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G: per-tenant-before-claim wording conflicts with FOR UPDATE SKIP LOCKED claim scan |
| RELATED_FINDINGS | AUTH-023/032; B1-043 |
| DESIGN_REMEDIATION | Split OUTBOX_CLAIM_SYSTEM_AUTHORITY vs OUTBOX_PER_MESSAGE_AUTHORITY; process/credential/pool isolation; forbidden financial/Q-XS/mint/impersonation |
| SOURCE_DOCUMENT | `SERVICE_AUTHORITY_PROFILES.md` |
| SECTION | PROFILE_OUTBOX_SYSTEM_WORKER |
| REMAINING_RUNTIME_PROOF | Claim isolation; two-pools-in-one-process insufficient |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_IN_PROFILE_SPEC` |

## G-SDA-MED-003 — Restricted Billing privileges

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G: “SELECT scoped” ambiguous; column SELECT would bypass function boundary |
| RELATED_FINDINGS | AUTH-C009; EXECUTE 000108 deny |
| DESIGN_REMEDIATION | Billing runtime: EXECUTE on individually approved family functions only for protected cross-schema access; deny direct table/column SELECT/DML in foreign schemas; PUBLIC EXECUTE revoked; 000108 EXECUTE denied |
| SOURCE_DOCUMENT | `IDENTITY_AND_PRIVILEGE_MATRIX.md` |
| SECTION | Billing runtime login |
| REMAINING_RUNTIME_PROOF | Privilege probes B1-038/047 |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_IN_PRIVILEGE_SPEC` |

## G-SDA-MED-004 — Cross-service lock contract

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G I1–I5; billing steps 1–9 vs proposed Grant-between-Action-and-Decision |
| RELATED_FINDINGS | C-SDA-MED-001 |
| DESIGN_REMEDIATION | Inter-service lock dependency graph; billing grant after evidence lock; shipment proposal pending C+G |
| SOURCE_DOCUMENT | `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md` |
| SECTION | Full graph |
| REMAINING_RUNTIME_PROOF | Inversion scenarios |
| REQUIRES_J_ACCEPTANCE | YES |
| DESIGN_STATUS | `REMEDIATED_AS_DESIGN_BLOCKER_PENDING_C_G` |
| DESIGN_BLOCKER | `GLOBAL_LOCK_ORDER_ACCEPTED=NO_PENDING_REVIEWS` |

## G-SDA-LOW-001 — Traceability

| Field | Value |
| --- | --- |
| ORIGINAL_EVIDENCE | Agent G: PR436 cited `f3caccb0`; reviewed head `229e75e8`; seven B1A docs byte-identical |
| RELATED_FINDINGS | None |
| DESIGN_REMEDIATION | Cite PREVIOUS_REFERENCE and REVIEWED_REFERENCE; separate current main |
| SOURCE_DOCUMENT | This register; `CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md`; `AGENT_B_C_G_DEPENDENCIES.md` |
| SECTION | Reference heads |
| REMAINING_RUNTIME_PROOF | N/A |
| REQUIRES_J_ACCEPTANCE | NO |
| DESIGN_STATUS | `REMEDIATED` |
| BYTE_LEVEL_SEVEN_FILE_SCOPE | CONFIRMED_SAME between `f3caccb0` and `229e75e8` for the seven `b1a/B1_*.md` files |

## Canonical DWL findings (Agent C confirmed mapping)

Source: Agent C report citing Agent J R2 on reviewed head `27f6c12c` (strings not in git; **mapping from confirmed C report**, not invented repo paths).

| ID | Canonical meaning |
| --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER |
| J-DWL-R2-MED-003 | ACTION_BINDING |
| J-DWL-R2-LOW-001 | MARKER_RETENTION |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY |

`J-B1A-MED-003` remains open cross-reference to Shipment command authority (not closed here).

## Design blockers remaining

1. Global lock order not accepted pending compatible C and G review.
2. Trusted issuer boundary still unproven on main.
3. Runtime proofs for AUTH/C-DWL/B1 matrices not executed.
4. GRANT-018/019/020 remain open/partial.
5. PR437 post-merge Controller acceptance pending Agent H.
