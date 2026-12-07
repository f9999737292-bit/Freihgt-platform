# Autopilot implementation plan 0.6A

No activation date is promised. Effort is engineering time, not a calendar commitment. Infrastructure is `BLOCKED_ENVIRONMENT`.

## Already done

Do not repeat these stages:

| Stage | State on 2026-12-07 |
| --- | --- |
| 0.3A scheduler | Merged, PR #317. |
| 0.3B PostgreSQL queue | Merged, PR #318 and #321. |
| 0.3C1 dry-run worker | Merged, PR #320. AP03C1-001 and AP03C1-002 closed on that merge. |
| 0.3C2 budget controller and launch ledger | Merged, PR #322, with later mock-only orchestration still open as draft PR #329. |
| 0.4 monitor classifier | Merged, PR #413 and #415. Inactive candidate remains under the monitor tree. |
| 0.5F SQLite budget gate and 0.5G dispatch adapter | Implemented on open draft PR #418, head `af4ec341`. Not on `main`. |
| 0.4A readiness gate | Implemented on open draft PR #403, head `a068ab6a`. Not on `main`. J accepted an older head for dry-run only. |

## Remaining sequence

### 0.6A — this discovery

Existing: the documents in this directory. Missing: nothing further in this stage. Approval: controller reads this pack. Effort: complete. Blockers: none for the document. Tests: two static unit tests, recorded in the readiness note.

### 0.6B — outstanding security remediation

Existing: fixes on the two draft branches. Missing: rebase of PR #403 and PR #418 onto `329a617e`, a fresh J review of those new heads, and an explicit J decision on WAL001, STOP-TOCTOU, F001, and F003. Required files stay inside `tools/bintrans_autopilot`, `tools/bintrans_autopilot_monitor`, and `docs/engineering/autopilot`. Dependency: 0.6A. Tests: existing autopilot unit tests plus the monitor suite on the rebased head. Approval: Agent J. Effort: 3 to 5 engineer-days, plus review time. Security blocker: stale reviews. Infrastructure blocker: none for the rebase.

### 0.6C — trusted dispatch integration

Existing: `GitHubDispatchAdapter` and the budget gate on PR #418. Missing: those files on `main`, a live credential set created by the owner, and a proven cancel path. This is not a second adapter. Dependency: 0.6B. Tests: offline adapter tests plus one credential-scope check that prints no secret. Approval: controller GO before any real call. Effort: 2 to 4 engineer-days after the rebase. Security blocker: self-approval is still impossible to satisfy positively, and that is intentional until a trusted reviewer source exists.

### 0.6D — independent security and budget acceptance

Existing: J reports through R5 on older heads. Missing: one report that names the rebased SHAs and states whether the paid pilot residuals are accepted. Dependency: 0.6C design freeze. Tests: J re-runs the security probes. Approval: Agent J. Effort: 2 to 3 review days. Blocker: GitHub Free cannot prove hosted bypass prevention.

### 0.6E — first controller-approved paid pilot

Existing: the proposal in `AUTOPILOT_FIRST_PAID_PILOT_0_6A.md`. Missing: monetary cap, credentials, and the GO. Dependency: 0.6D. Tests: the single-run evidence list. Approval: controller. Effort: one controlled day after the GO. Blocker: provider billing visibility is HTTP 404.

### 0.6F — 24-hour soak

Existing: H06-001 through H06-025 as a specification. Missing: a host and every test execution. Dependency: 0.6E. Approval: controller. Effort: one day of runtime plus preparation. Blocker: `BLOCKED_ENVIRONMENT`.

### 0.6G — limited 24/7 activation

Existing: nothing resident. Missing: supervisor on `main`, alerting, backup, and a proven STOP that survives restart. Dependency: 0.6F pass. Approval: a separate activation GO. Effort: not estimated beyond the blockers. Do not start this stage from the current tree.

## Shortest path

Rebase and re-review PR #403 and PR #418. Do not rebuild the queue, the dry-run worker, or the offline adapter. Keep Autopilot disabled until 0.6D.
