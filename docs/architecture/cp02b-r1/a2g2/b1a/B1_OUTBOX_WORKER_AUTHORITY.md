# B1A outbox worker authority

Family: `Q-B-18`, table `billing.freight_cost_outbox` (`000055`).

No role, grant, or worker code is created here. `OUTBOX_RUNTIME_CHANGED=NO`.

## What the statements do

`InsertTx` writes one row with a caller-supplied `id` and `tenant_id`, inside the settlement or register transaction (`FreightCostOutboxEmitter`). Duplicate insert is detected as a unique violation on `(tenant_id, event_type, aggregate_id, source_revision)`. The insert path does not `SELECT` other tenants' jobs.

`ClaimPendingForPublisher` selects pending rows with `FOR UPDATE SKIP LOCKED` and no tenant predicate, then sets `locked_at`, `locked_by`, and `attempts = attempts + 1` where `id` and `status = 'PENDING'`.

`MarkPublished` sets `status = 'PUBLISHED'` only when `id`, `status = 'PENDING'`, and `locked_by` match the worker id.

`ReleaseWithRetry` returns the row to `PENDING`, sets `available_at` and `last_error_code`, and clears the lock, under the same `id` / `PENDING` / `locked_by` predicate.

`MarkFailed` sets `status = 'FAILED'` under the same predicate. The worker does this when the publish error is permanent or `attempts` has reached `MaxAttempts` (`internal/outbox/worker.go`).

Gauge queries count `PENDING`, count `FAILED`, and compute the age of the oldest `PENDING` row. They have no tenant predicate. The repository method exists. The poll loop calls claim, not the gauge.

None of the worker `UPDATE` statements assign `tenant_id`, `payload`, `event_type`, `aggregate_id`, or `source_revision`.

`cmd/server/main.go` builds one pool. The emitter and the worker both receive repositories from that pool when `cfg.Outbox.Enabled` is true.

## Classification of the missing tenant predicate

The missing predicate is **mixed execution context** with two different meanings:

1. **Legitimate system-wide worker requirement.** The worker's job is to publish every due `PENDING` row, across tenants, in `created_at, id` order, without a tenant assigned to the process. `SKIP LOCKED` is how concurrent workers avoid claiming the same row. Adding `tenant_id = $actor` would stop that schedule. This freeze does not add that predicate.
2. **Missing tenant boundary on the API login.** The same pool can run the claim. An API login that holds claim `UPDATE` can lock a job for any tenant. The job's `tenant_id` is authoritative for the payload that was inserted with the financial write. It is not a filter on the claim.
3. **Existing architectural gap.** There is no second database principal. The shared `freight` login can both write financial tables and claim any outbox row. Option C below is not available. This gap is the same shared-login condition as `J-A2G2-HIGH-001`, applied to the outbox. It is not a new finding id.

## Options

### A — Billing API login and a separate outbox worker login

`billing_runtime` (Decision 005 attributes):

- `INSERT` on the outbox columns the insert names.
- No `SELECT` of pending rows.
- No `UPDATE` of lock, status, attempts, or error columns.
- Cannot claim a foreign-tenant job because it cannot run the claim statements.

`billing_outbox_worker` (proposed label, not created):

- `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`.
- Not a member of `billing_runtime`, `freight`, `freight_migrations`, `shipment_runtime`, `document_runtime`, or `company_runtime`.
- `SELECT` on the claim column list and `UPDATE` on `locked_at`, `locked_by`, `attempts`, `status`, `published_at`, `available_at`, `last_error_code`.
- No `UPDATE` on `tenant_id`, `payload`, `event_type`, `aggregate_id`, `source_revision`, `schema_version`.
- No `INSERT` and no `DELETE` on the outbox.
- No privilege on settlements, registers, items, documents, invoices, obligations, or cross-schema tables.
- No `EXECUTE` on `000108` or on the proposed cross-schema functions.

This is the recommended split. Two principals are the minimum that lets the API enqueue inside its financial transaction while keeping claim off that login.

### B — One billing login plus a restricted outbox function

A `SECURITY DEFINER` function would perform claim, ack, retry, and fail. `EXECUTE` would belong to the worker principal. If the only principal is `billing_runtime`, granting `EXECUTE` gives that login the claim, which fails the rule that the API login cannot claim arbitrary foreign-tenant jobs. Option B therefore still needs a second principal to hold `EXECUTE`. It adds a function without removing the need for option A's login split. It is the fallback only if the controller wants the worker DML hidden inside a function owned by `freight_migrations`. The function would follow the same `search_path = pg_catalog` rules as the cross-schema contract and would not take a tenant argument.

### C — Existing approved equivalent

No approved principal today isolates the worker. The shared `freight` login is the bypass recorded in `000103`. Option C is not selected.

## Recommendation

`OUTBOX_WORKER_LOGIN_RECOMMENDATION=SEPARATE_LOGIN_OPTION_A`

`OUTBOX_PRIVILEGE_ISOLATION_DESIGNED=YES` as a design. It is not implemented.

`OUTBOX_CROSS_TENANT_REQUIREMENT_VERIFIED=YES` as a reading of the claim SQL and `000055`. It is not a runtime test. The claim statement has no tenant predicate because the worker schedules every due pending row. That reading does not by itself authorize a grant.

## Checks the later implementation must meet

| Check | Design |
| --- | --- |
| API login cannot claim an arbitrary foreign-tenant job | API login has no claim `SELECT` or `UPDATE` (`B1-028`) |
| Worker access is limited to outbox operations | Worker grants are the columns above (`B1-027`) |
| Worker cannot read unrelated financial records | No privilege on financial tables (`B1-029`) |
| Worker cannot elevate | `NOINHERIT`, no membership in `freight` or `freight_migrations`, `SET ROLE` fails (`B1-030`) |
| Job tenant identity stays authoritative | Worker `UPDATE` list excludes `tenant_id` and the identity columns of the unique key |
| Retries preserve idempotency | Retry leaves the same primary key and the same unique key. `attempts` increments on claim. `available_at` moves forward. Status returns to `PENDING` |
| Duplicate financial effects are prevented | Unique key rejects a second insert for the same tenant, event type, aggregate, and source revision. `MarkPublished` requires `PENDING` and the locking worker. The worker does not write settlement or register rows. Publish side effects outside the database stay the worker's HTTP call; a second publish of an already `PUBLISHED` row does not match the `PENDING` predicate |
| Legitimate cross-tenant scheduling is preserved | Claim stays unfiltered by tenant, and only the worker login can run it |

The API and the worker need two pools in a later B1C change. Today one pool cannot hold both identities. B1A does not change `main.go`.

If the outbox is disabled, the worker pool is not opened. The API identity is never substituted for the worker, and the `freight` DSN is never substituted for either.
