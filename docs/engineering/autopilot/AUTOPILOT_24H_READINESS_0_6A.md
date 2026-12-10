# BINTRANS Autopilot 24h recovery and readiness 0.6A

Status: discovery only. This document does not enable Autopilot, a worker, a schedule, a paid call, a merge, or a deploy.

Checked on 2026-12-07 from a clean worktree of `origin/main`.

| Control | Observed value |
| --- | --- |
| `origin/main` | `329a617ee2531c7312835ca2ed2d19efeee6ae14` |
| Main CI | run `47784463454`, event `push`, conclusion `SUCCESS`, 76/76 checks |
| Migration head | `000108_pod_completed_delivery_evidence_authority` |
| E2E schema pin | `standSchemaVersion = 108` in `tests/bintrans-e2e-transport-flow/stand_guard.go` |
| PR #317, #318, #320 | `MERGED` |
| PR #403 | `OPEN`, draft, head `a068ab6af64f14699304752956a192746dc23bf7`, base `892361db87985f35132aef86550a025909af648a` |
| PR #418 | `OPEN`, draft, head `af4ec3417f936d5e7eb178385ddd161a067c8f62`, base `af908a08cdb3c7854b1fefa515217a62f3def084` |
| PR #426, #429, #430 | `MERGED`. PR #430 is the main merge commit above |
| PR #431 | `OPEN`, draft. This discovery does not touch it |

PR #403 and PR #418 are behind current `main`. Neither readiness gate nor the monitor budget gate is on `main`.

## Decision

Limited 24/7 development automation is a product priority. It is not ready to run. The next work is security remediation and an exact-head independent review of the two open Autopilot drafts after they are rebased onto `329a617e`. No activation date is committed.

Companion documents:

- [AUTOPILOT_ARCHITECTURE_INVENTORY_0_6A.md](AUTOPILOT_ARCHITECTURE_INVENTORY_0_6A.md)
- [AUTOPILOT_FINDINGS_REGISTER_0_6A.md](AUTOPILOT_FINDINGS_REGISTER_0_6A.md)
- [AUTOPILOT_FIRST_PAID_PILOT_0_6A.md](AUTOPILOT_FIRST_PAID_PILOT_0_6A.md)
- [AUTOPILOT_SOAK_TEST_0_6A.md](AUTOPILOT_SOAK_TEST_0_6A.md)
- [AUTOPILOT_IMPLEMENTATION_PLAN_0_6A.md](AUTOPILOT_IMPLEMENTATION_PLAN_0_6A.md)

## What already exists on main

The merged path is a dry-run foundation:

- File scheduler and queue from PR #317, merge `116d7c9544717ead8b6e3745e563b4cd49b87de4`.
- PostgreSQL queue, lease, retry-to-dead, and tenant RLS from PR #318 and the isolation fix in PR #321.
- Dry-run worker from PR #320, merge `e031d90c6306b7e6b1aa0a7621e3be4484e0d8dc`. `AutopilotWorker` accepts only `mode == "dry_run"`.
- PostgreSQL budget controller from PR #322. `BudgetController.autopilot_enabled` and `paid_automation_enabled` are set false in the constructor. `budget_max_charged_cents` in `autopilot.config.json` is `0`.
- Disabled dispatcher from PR #311. `runtime_enabled` in `config.py` requires both the committed flag and `AUTOPILOT_ENABLED=true`, and it returns `emergency_stop_env` when `AUTOPILOT_EMERGENCY_STOP=true`.
- Unknown-cost denial from PR #314. Pricing source in the committed config is `unverified`.
- Read-only Actions monitor prototype from PR #413 and PR #415. On `main` this package has no budget gate and no dispatch adapter.

`autopilot.config.json` keeps `autopilot_enabled` false and `contract_approvers` empty. Protected branches are `main` and `master`.

## What is not on main

PR #403 contains the disabled 24/7 readiness gate: `supervisor.py`, `readiness.py`, `audit_gateway.py`, `audit_journal.py`, and the trust-storage ADR. `AuditGateway.submit` ends in `_blocked`. A packet that says `reviewer="agent-j"` does not authenticate the reviewer. That code is absent from `329a617e`.

PR #418 contains `budget_gate.py`, `dispatch_adapter.py`, the unpublished budget-dispatch candidate, and the lab workflow fixtures. `GitHubDispatchAdapter` is an offline adapter. The lab repository `f9999737292-bit/bintrans-autopilot-security-lab` has a published copy of that candidate from a later lab commit, with `AUTOPILOT_EMERGENCY_STOP=true`. That publication is not a product-repo workflow and was not dispatched by this discovery.

## Environment

No dedicated worker host is recorded in the repository, and this discovery did not connect to staging or production. A compose example exists only on the unmerged PR #403 branch. The 24/7 runtime is `BLOCKED_ENVIRONMENT`.

## Local checks actually run

From `tools/bintrans_autopilot` with `PYTHONPATH` set to `tools`:

`python -m unittest tests.test_postgres_queue_03b.StaticQueueTests.test_platform_migration_head_is_000108 tests.test_dispatcher.DispatcherTests.test_emergency_stop_makes_no_cursor_call`

Result: 2 tests, OK. PostgreSQL integration, hosted execution, and the soak scenarios were not run.
