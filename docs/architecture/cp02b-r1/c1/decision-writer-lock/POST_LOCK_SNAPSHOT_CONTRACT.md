# Post-lock snapshot contract

Default isolation on this platform is PostgreSQL `READ COMMITTED`. A statement sees rows committed before that statement starts. A later statement in the same transaction sees commits that landed after the previous statement.

PostgreSQL 13.3.2: `SELECT FOR SHARE` and `SELECT FOR UPDATE` wait for a conflicting lock. After the wait, under `READ COMMITTED`, the locking statement locks and returns the current committed version of the target row. A join to a different table in that same statement still uses the snapshot from the start of the statement, which is before the wait.

`POST_LOCK_FRESH_READ_CONTRACT=SEPARATE_STATEMENT_AFTER_LOCK_RETURNS`.

`READ_COMMITTED_SNAPSHOT_CONTRACT=DECISION_READ_IS_NOT_THE_LOCK_STATEMENT`.

A single `SELECT` that locks the action and joins `transport.transport_execution_pod_requirement_decisions` is not the authorization read. The decision rows are not the rows the lock waited on. The latest decision must be selected by a new statement after every required lock has been granted.

## Required statement order for the future billing reader

The reader is not implemented in this discovery. Agent G owns that function. The order is the dependency.

1. Begin the billing transaction. Do not read the decision table before the locks below.
2. Lock each parent execution `FOR SHARE`, ids ascending.
3. Lock each `current_revision_id` `FOR SHARE`, ids ascending.
4. Lock each applicable `DELIVERY` action `FOR SHARE`, ids ascending.
5. New statement: re-read execution `operating_tenant_id` and `current_revision_id`. If either changed, fail closed. Do not use the pre-wait values.
6. New statement: re-read revision `status`, `execution_id`, and `operating_tenant_id`. `status` must be `ACTIVE`.
7. New statement: re-read action type and pins.
8. New statement: select the current decision.

```sql
SELECT id, decision_version, execution_id, execution_revision_id, decision_state, pod_required, required_document_type
FROM transport.transport_execution_pod_requirement_decisions
WHERE operating_tenant_id = $1
  AND execution_action_id = $2
ORDER BY decision_version DESC
LIMIT 1
```

9. If that revision id is not the revision locked in step 3, fail closed.
10. Only then evaluate evidence and commit the financial write.
11. Hold the `FOR SHARE` locks until commit or rollback.

`DECISION_CURRENT_SELECTION_RULE` stays `decision_version DESC`. There is no `is_current` column. A higher version is the current row even when `supersedes_decision_id` is null, because the insert trigger allows that shape (`000098` lines 170–182).

## Required statement order for the future decision writer

1. Lock the execution `FOR SHARE`, or keep an earlier `FOR UPDATE`.
2. Lock the revision `FOR SHARE` when the new row names one. `KNOWN` requires one.
3. Lock the action `FOR NO KEY UPDATE`.
4. New statements re-read execution, revision, stop, and action. Reject `POD_REQUIREMENT_SUBJECT_MISMATCH` or `POD_REQUIREMENT_REVISION_MISMATCH` when pins moved. Reject a revision whose `status` is not `ACTIVE` for a `KNOWN` decision.
5. New statement: `SELECT COALESCE(MAX(decision_version), 0)` for the same operating tenant and action.
6. `INSERT` one row with `decision_version = max + 1` in the same transaction. If `supersedes_decision_id` is set, it must be the row that held that max.
7. On any error, roll back. The insert, the version, and the locks disappear together.

## Wait scenario

1. Writer holds the action `FOR NO KEY UPDATE` and has not committed.
2. Reader starts `SELECT ... FOR SHARE` on that action and waits.
3. Writer inserts the new decision and commits.
4. Reader's lock statement returns and now holds `FOR SHARE` on the action.
5. Reader's next statement selects `ORDER BY decision_version DESC LIMIT 1` and sees the committed decision.
6. Reader authorizes from that row, not from a query issued before step 2.

If the reader selected the decision before step 2, that result is stale. Recheck-to-commit must not reuse it.

## Changes while waiting

| Change while the reader waits | What the fresh statements see |
| --- | --- |
| New decision version committed | Step 8 returns the higher `decision_version` |
| Revision status committed to `SUPERSEDED` | Step 6 sees the new status because the reader's `FOR SHARE` was waiting on that `FOR NO KEY UPDATE`. After grant, the row is the updated row |
| `current_revision_id` changed | Step 5 sees the new id. The reader must lock that new revision before the decision read, or fail closed |
| Action pins changed by `UPDATE` | Step 7 sees the updated pins. `FOR SHARE` waited for that update |
| Writer rolls back | Reader locks the pre-existing action and reads the pre-existing max version |

The execution `FOR UPDATE` already taken by shipment confirm (`transport_execution_command_repository.go` lines 75–80) makes a same-execution insert wait the whole command transaction. The decision read at line 540 is already a later statement. That path matches the fresh-read shape for the execution it locked. It does not implement the billing `FOR SHARE` reader, and it does not lock the revision.

`transport.pod_completed_delivery_evidence_exists` is `VOLATILE` (`000108` lines 19–20). Volatility means the planner may re-execute it. It does not mean a read performed before a lock wait is refreshed. The future billing authority function must stay `VOLATILE`, must lock execution, revision, and action `FOR SHARE` before any decision lookup, and must issue that lookup as the next statement. A join of the decision table inside the locking statement is not the lookup. This freeze does not create that function. The writer function uses the same split: lock, then a new statement for `MAX(decision_version)`.

## Reader commit ordering

The financial write commits in the same transaction that holds the action `FOR SHARE`. A decision insert that needs `FOR NO KEY UPDATE` on that action cannot commit until the reader commits or rolls back. After the reader commits, a newer decision applies to the next transaction. It does not rewrite the committed financial row.

`C-DWL-024` is the future test of this window. It is not executed here.
