# Autopilot architecture and runtime inventory 0.6A

Baseline: `origin/main` `329a617ee2531c7312835ca2ed2d19efeee6ae14`. A component is `IMPLEMENTED` only when the code is on that commit. Code that exists only on an open draft is `PARTIALLY_IMPLEMENTED` or `DESIGNED_ONLY` as stated.

| Component | Status | Evidence |
| --- | --- | --- |
| Queue | IMPLEMENTED | `PostgresQueue` in `tools/bintrans_autopilot/postgres_queue.py`. File queue remains in `task_queue.py`. Claim uses `FOR UPDATE SKIP LOCKED`. |
| Scheduler | IMPLEMENTED | `Scheduler.dry_run_main` in `scheduler.py`. PR #317. It does not start a resident 24/7 process. |
| Worker | IMPLEMENTED | `AutopilotWorker` in `worker.py`. Constructor rejects every mode other than `dry_run`. Handler allowlist is the dry-run handler. |
| Worker supervisor | PARTIALLY_IMPLEMENTED | `supervisor.py` is on PR #403 at `a068ab6a`, not on `main`. J reviewed an earlier head and recorded that the supervisor does not launch processes. |
| Lease management | IMPLEMENTED | `JobLease`, `claim`, `renew_lease`, `requeue_expired` in `postgres_queue.py`. Worker stores lease loss in a local dict inside `_run_acquired`. |
| Heartbeat | PARTIALLY_IMPLEMENTED | `AutopilotWorker._heartbeat` writes `WorkerMetrics.worker_heartbeat`. There is no external alerter and no resident process. |
| Retry policy | IMPLEMENTED | `PostgresQueue.fail` moves a retryable job to `PENDING` until `max_attempts`, then `DEAD`. Non-retryable jobs become `FAILED`. |
| Dead-letter handling | IMPLEMENTED | Status `DEAD` is counted by the worker metrics query. There is no separate operator drain service. |
| Idempotency | IMPLEMENTED | Queue payload digest and same-execution comparison in `postgres_queue.py`. Dispatcher skips a finished run and refuses a moved head SHA. |
| Tenant isolation | IMPLEMENTED | Queue RLS is enabled in `postgres_queue.py` (`ENABLE ROW LEVEL SECURITY`). Tenant arguments are required on claim and status. |
| RLS | IMPLEMENTED | Forced RLS is part of the queue SQL checked by `StaticQueueTests`. Platform shipment tables are outside this inventory. |
| Audit trail | PARTIALLY_IMPLEMENTED | Dispatcher and budget controller record local state. Hash-chain `audit_journal.py` is only on PR #403. J left the journal anchor incomplete at head `9a6ec77f`. |
| Budget Gate | PARTIALLY_IMPLEMENTED | On `main`, `BudgetController` is the PostgreSQL cents ledger from PR #322, with zero configured spend. The SQLite monitor gate `budget_gate.py` is only on PR #418. |
| Paid execution ledger | PARTIALLY_IMPLEMENTED | `usage_journal.py` and `BudgetController` tenant ledger exist. Pricing source is `unverified`. The monitor ledger is not on `main`. |
| Dispatch intent | PARTIALLY_IMPLEMENTED | Launch-intent tables are covered by the merged 0.3C2 R6 tests. `GitHubDispatchAdapter` intent handling is only on PR #418. |
| Trusted Dispatch Adapter | PARTIALLY_IMPLEMENTED | `GitHubDispatchAdapter.perform` is on PR #418 head `af4ec341`. It is not on `main`. This discovery made no provider call. |
| Cloud agent API integration | DESIGNED_ONLY | `cursor_api.py` exists. Committed config has empty model ids, `cost_approved: false`, and `budget_max_charged_cents: 0`. No Cloud Agent call was made. |
| STOP mechanism | PARTIALLY_IMPLEMENTED | `runtime_enabled` and `BudgetController.evaluate_kill_switch` honor `AUTOPILOT_EMERGENCY_STOP` and `EMERGENCY_STOP_FILE`. The monitor's third stop check is only on PR #418. |
| Kill switch | IMPLEMENTED | `evaluate_kill_switch` fails closed on store failure and emergency stop. It does not cancel an already accepted provider job. |
| Recovery after crash | PARTIALLY_IMPLEMENTED | `requeue_expired` recovers a lost lease for the dry-run worker. SQLite WAL backup is only on PR #418. A 24h crash drill has not been run. |
| Controller authorization | DESIGNED_ONLY | `contract_approvers` is empty. No controller identity is bound to a live credential. |
| Agent J independent review | PARTIALLY_IMPLEMENTED | `AuditGateway.submit` on PR #403 always returns `blocked` with `reviewer_authenticated = False`. It is not on `main`, and the current PR head is newer than the reviewed SHA. |
| Secrets management | PARTIALLY_IMPLEMENTED | Queue and usage journal reject embedded credentials. Live monitor tokens were not created. Secret values were not read. |
| Monitoring and alerting | NOT_STARTED | Heartbeat is an in-process timestamp. No pager, log shipper, or dedicated host check exists in this repository. |

## Runtime gaps

| Requirement | Status |
| --- | --- |
| Dedicated Linux host | `BLOCKED_ENVIRONMENT`. No host was verified. Staging and production were not contacted. |
| Persistent queue | Code exists. No resident database was started. |
| Persistent budget ledger | PostgreSQL ledger code exists. SQLite monitor ledger is off `main`. No live ledger was created. |
| Worker restart policy | Draft supervisor on PR #403 only. |
| Health checks, log rotation, backup, administrative access | Not provisioned. |
| Secrets provisioning | Not done. |

## Authorization boundary for a future limited mode

| Operation | Boundary |
| --- | --- |
| Read-only CI monitoring | Allowed only after a controller GO, against the repository named in the task, with a read-only credential. |
| CI failure classification | Allowed as a local or read-only classification. It must not open a provider run. |
| Task preparation and draft PR | Allowed on an explicitly named branch. Merge stays manual. |
| Local tests | Allowed in a task worktree. They are not a soak pass. |
| Independent audit scheduling | A human or controller schedules Agent J. The worker cannot schedule or approve its own review. |
| Automatic merge, deploy, migration apply | Forbidden in the initial mode. |
| Staging or production mutation | Forbidden. |
| Secret changes, budget increase, self-approval | Forbidden. |
| Changes to stop, kill switch, or audit gate | Forbidden unless a separate controller review names those files. |
