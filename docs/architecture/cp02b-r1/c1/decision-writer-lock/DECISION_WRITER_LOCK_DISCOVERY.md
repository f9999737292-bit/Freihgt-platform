# Decision Writer Lock discovery 0.1A

Status: architecture discovery. This directory is not a runtime contract until a later Controller implementation GO.

Baseline inspected: `origin/main` `329a617ee2531c7312835ca2ed2d19efeee6ae14`. Main CI run `47784463454` is success, 76/76. PR #426 merge `69e704a10073eca7e32750e3d4598257a45f95ab`, PR #429 merge `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae`, and PR #430 merge `329a617ee2531c7312835ca2ed2d19efeee6ae14` are ancestors of that main. Repository migration head is `000108`. E2E `standSchemaVersion` is 108 in `tests/bintrans-e2e-transport-flow/stand_guard.go`.

PR #431 remains Draft. Its head `c2d07cb3b616b52349cd858f342ed82339b5884d` was read as an unmerged reference. Its base is `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae`, not current main. Agent G is resyncing that branch in parallel. Nothing in this discovery edits PR #431. Unmerged text in PR #431 is not the runtime contract.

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

Extend the existing `BEFORE INSERT` function so every insert that cannot disable triggers locks, in this order:

1. The parent execution, `FOR SHARE`, unless this transaction already holds `FOR UPDATE` on that row.
2. The decision's revision, `FOR SHARE`, when `execution_revision_id` is not null. `KNOWN` rows already require a revision.
3. The action, `FOR NO KEY UPDATE`.
4. Re-read execution, revision, stop, and action in a new statement.
5. Then apply the checks that `000098` already applies.
6. Insert exactly one decision row in the same transaction.

`FOR SHARE` on the action is not the writer lock. Two `FOR SHARE` locks do not conflict, so a writer that only shared the action would not wait for a billing reader that also shared it. `FOR NO KEY UPDATE` conflicts with the reader's `FOR SHARE`.

Do not treat `xmax` as a tenant authorization boundary. Do not add `SECURITY DEFINER` to this trigger. Do not reserve a migration number in this discovery.

## Companion documents

| File | Scope |
| --- | --- |
| `CURRENT_DECISION_WRITER_INVENTORY.md` | Tables, writers, version rule, current locks |
| `DECISION_WRITER_LOCK_ORDER_MATRIX.md` | Per-row lock proposal and inversion counterexamples |
| `POST_LOCK_SNAPSHOT_CONTRACT.md` | READ COMMITTED fresh read after the wait |
| `DECISION_WRITER_PRIVILEGE_AND_BYPASS_MODEL.md` | Who can disable the trigger |
| `AGENT_G_A2G2_DEPENDENCY_CONTRACT.md` | Reader and writer contract for A2G2 0.1B2 |
| `DECISION_WRITER_ACCEPTANCE_MATRIX.md` | C-DWL-001 through C-DWL-025, not executed |
| `MIGRATION_AND_ROLLBACK_PROPOSAL.md` | Future UP/DOWN, no file and no number |
| `FINANCIAL_LIFECYCLE_DEPENDENCY.md` | Shipment status graph, not a closeout implementation |

`DOCS_ONLY=YES`. No trigger, migration, grant, role, or runtime flag is changed here.
