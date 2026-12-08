# Decision Writer Lock discovery 0.1A

Status: architecture discovery. This directory is not a runtime contract until a later Controller implementation GO.

Baseline inspected: `origin/main` `329a617ee2531c7312835ca2ed2d19efeee6ae14`. Main CI run `47784463454` is success, 76/76. PR #426 merge `69e704a10073eca7e32750e3d4598257a45f95ab`, PR #429 merge `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae`, and PR #430 merge `329a617ee2531c7312835ca2ed2d19efeee6ae14` are ancestors of that main. Repository migration head is `000108`. E2E `standSchemaVersion` is 108 in `tests/bintrans-e2e-transport-flow/stand_guard.go`.

Historical reference, unchanged: when this discovery was written, PR #431 was Draft at head `c2d07cb3b616b52349cd858f342ed82339b5884d` and its base was `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae`. That sentence is the record of what was read then. It is not the later reference.

Freeze-time reference, J-DWL-LOW-001: at the start of this freeze PR #431 was OPEN and DRAFT at `9cfbaedfa94d4bb7a029838e6c276d093ab97531`, base `329a617ee2531c7312835ca2ed2d19efeee6ae14`. Before publication, Agent G merged that pull request. `origin/main` became `add9272dddc1b48115b5cc2341f6f0855b4c5bfb`. The merge adds no migration and does not change the E2E pin. This branch was not resynced and was not pushed. PR #431 was not edited by this work.

No open shipment-service pull request was found that changes execution, revision, or action lock sites on this baseline. Draft PR #428 is gateway document ownership and does not change the decision table. This worktree is `discovery/cp02b-decision-writer-lock-v0.1a` and does not touch Agent G's worktree.

## Question

A financial reader can observe one POD requirement decision, recheck it, and commit a financial write while another transaction inserts a newer decision for the same action. The insert is a new row. Locking the previous decision row does not block it.

## What is true on this main

`transport.validate_pod_requirement_decision_insert` reads the action, stop, and revision with plain `SELECT`. It does not take `FOR SHARE`, `FOR NO KEY UPDATE`, or `FOR UPDATE`. See `infrastructure/migrations/000098_tms_pod_requirement_decision_foundation_v0_4d.up.sql` lines 136–183.

The foreign keys on that insert take `FOR KEY SHARE` on the referenced parent rows. Official PostgreSQL 13.3 says `FOR KEY SHARE` conflicts only with `FOR UPDATE`. It does not conflict with `FOR SHARE` or `FOR NO KEY UPDATE`. Source: https://www.postgresql.org/docs/current/explicit-locking.html Table 13.3.

There is no product Go writer that inserts `transport.transport_execution_pod_requirement_decisions`. `PODRequirementRepository` reads the latest version and its comment states that it does not insert. Inserts exist in integration tests and in the SQL capability of the table owner. `shipment_runtime` has `SELECT` only (`000105` line 58).

Current shipment confirm and financial-status paths lock `transport.transport_executions` `FOR UPDATE` before they read the latest decision. That mode does conflict with the insert's `FOR KEY SHARE` on the same execution, so an insert that references that execution waits until those transactions end. That is not an action lock, and it is not the billing reader's proposed `FOR SHARE` protocol.

Billing-register-service has no read of the decision table. The billing stale-commit scenario is therefore an architectural counterexample and a future activation blocker. It is not a reached production billing transaction on this baseline.

## Recommended enforcement

The 0.1A text recommended extending the `BEFORE INSERT` trigger. Controller decision C-001 supersedes that recommendation. The frozen design is a restricted writer function. The trigger remains the structural check for any session that can still `INSERT`. The runtime login cannot `INSERT`. See `CONTROLLER_DECISIONS_C_001_C_007.md` and `RESTRICTED_DECISION_WRITER_FUNCTION.md`.

`FOR SHARE` on the action is not the writer lock. `FOR NO KEY UPDATE` is. Do not treat `xmax` as a tenant authorization boundary. Do not reserve a migration number.

## Companion documents

| File | Scope |
| --- | --- |
| `CURRENT_DECISION_WRITER_INVENTORY.md` | Tables, writers, version rule, current locks |
| `DECISION_WRITER_LOCK_ORDER_MATRIX.md` | Per-row lock proposal and inversion counterexamples |
| `POST_LOCK_SNAPSHOT_CONTRACT.md` | READ COMMITTED fresh read after the wait |
| `DECISION_WRITER_PRIVILEGE_AND_BYPASS_MODEL.md` | Who can disable the trigger |
| `AGENT_G_A2G2_DEPENDENCY_CONTRACT.md` | Reader and writer contract for A2G2 0.1B2 |
| `CONTROLLER_DECISIONS_C_001_C_007.md` | Frozen decisions. Implementation is not authorized |
| `RESTRICTED_DECISION_WRITER_FUNCTION.md` | Function contract and why a trigger does not deny direct INSERT |
| `GLOBAL_TRANSACTION_LOCK_ORDER.md` | Register versus authority order, including IncludeInRegister |
| `DEDICATED_SHIPMENT_LOGIN.md` | Login proposal. No role is created |
| `EXPLICIT_EVIDENCE_REVOCATION.md` | MED-001 design. No table is created |
| `CANONICAL_FINDINGS_REGISTER.md` | MED-001, MED-002, LOW-001 |
| `IMPLEMENTATION_DECOMPOSITION.md` | DWL-0.1B1 through DWL-0.1C, not authorized |
| `SECURITY_DEFINER_TRUST_MODEL.md` | Session identity, effective role, and untrusted caller arguments |
| `TRANSACTION_MARKER_TRUST_MODEL.md` | Why a GUC is not the second-call control |
| `COMMAND_KEY_COMPATIBILITY.md` | Existing command key and the action-binding gap |
| `REPLICATION_BOUNDARY.md` | Unknown replication configuration. `ENABLE ALWAYS` is not approved |
| `DECISION_WRITER_ACCEPTANCE_MATRIX.md` | C-DWL-001 through C-DWL-045, not executed |
| `MIGRATION_AND_ROLLBACK_PROPOSAL.md` | Future UP/DOWN, no file and no number |
| `FINANCIAL_LIFECYCLE_DEPENDENCY.md` | Shipment status graph, not a closeout implementation |

`DOCS_ONLY=YES`. No trigger, migration, grant, role, or runtime flag is changed here.
