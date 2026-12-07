# Migration and rollback proposal

`MIGRATION_REQUIRED=YES` before a product decision writer or a billing reader that depends on the action lock. `MIGRATION_NUMBER_RESERVED=NO`. This discovery does not create a file and does not choose `000109` or any other number. `NEW_MIGRATIONS_CREATED=NO`.

`MIGRATION_HEAD` stays `000108`. `E2E_SCHEMA_PIN` stays 108 until a later implementation changes both together. This proposal does not edit the pin.

## Future UP

Replace `transport.validate_pod_requirement_decision_insert` so the existing `BEFORE INSERT` trigger, still for each row and still not `SECURITY DEFINER`:

1. Loads the action, stop, and revision as it does now.
2. Locks the execution `FOR SHARE` by `(id, operating_tenant_id)` before it locks the action.
3. Locks the revision `FOR SHARE` when `execution_revision_id` is not null.
4. Locks the action `FOR NO KEY UPDATE`.
5. Re-reads those rows in new statements and then runs the current mismatch checks.
6. For `KNOWN`, rejects a revision whose `status` is not `ACTIVE`.
7. Rejects `decision_version` unless it equals one plus the max version already committed or inserted in this transaction for that tenant and action.
8. Keeps the update and delete immutability triggers.

In the same migration, `GRANT INSERT` on `transport.transport_execution_pod_requirement_decisions` to `shipment_runtime` only. No `INSERT` for `document_runtime`, `company_runtime`, or a billing login. No `EXECUTE` change for `transport.pod_completed_delivery_evidence_exists`. No new role. No `ENABLE ALWAYS` in this first cut, because that would also fire under replication and is a separate operator decision.

Do not `ALTER OWNER` of the function to `shipment_runtime`.

The change is `CREATE OR REPLACE FUNCTION`. It does not rewrite the table and does not need a backfill. Historical rows stay valid. The partial unique revision index stays as it is.

`CREATE OR REPLACE FUNCTION` takes a lock on the function. It does not take `ACCESS EXCLUSIVE` on the decision table for a table rewrite. Concurrent inserts wait only if they need to execute the function being replaced. Deploy the migration before starting a process that inserts decisions. Do not apply it to staging or production from this discovery.

## Future DOWN

Restore the function body that `000098` installed: the same checks, without the lock and re-read statements, without the active-revision check, and without the `max + 1` check. `REVOKE INSERT` on the decision table from `shipment_runtime`. Leave the immutability triggers in place.

DOWN is safe only while no application depends on the action lock. Agent G must not enable the billing reader until UP is applied, and must disable that reader before DOWN.

## UP-DOWN-UP

1. Apply UP on a disposable database.
2. As `shipment_runtime`, insert one valid decision and observe the wait against a concurrent `FOR SHARE` on the action.
3. Apply DOWN. Confirm `shipment_runtime` insert fails with insufficient privilege and the function no longer locks.
4. Apply UP again. Repeat the single-row insert.
5. Confirm `000098` down still drops the trigger, the function, and the table, and that this new migration is ordered so its down runs before `000098` down.
6. Confirm `000105` down does not need to revoke a privilege `000105` did not grant. The new migration owns the `INSERT` grant and its revoke.

## Ordering

| Step | Who |
| --- | --- |
| This discovery merged as docs | Agent C, later, only with Controller GO. Not this stage |
| J review of the contract | Agent J |
| UP of the locking trigger and the `INSERT` grant | Agent C implementation |
| Billing reader `FOR SHARE` and fresh decision read | Agent G A2G2, after that UP |
| Shared-login removal | Separate platform work. Until it lands, the table owner can disable the trigger |
| Runtime flags | Stay false through all of the above |

Agent G B1 document locks are independent and already described as `FOR SHARE` on document rows in the unmerged PR #431 note. They do not replace this trigger. Agent G must not ship the reader against a main that still has the unlocked insert trigger.

Rollback of the application is the reverse: stop the billing reader, then DOWN the trigger migration, then the previous `000108` head is the schema head again. Do not DOWN while a billing transaction still assumes the writer lock.

## Data validation

No existing decision rows need transformation. A future UP can count rows where `decision_version` is duplicated; the unique constraint already forbids that. It can report, and must not repair, `KNOWN` rows whose revision is no longer `ACTIVE`. Those rows are historical append-only facts. The new active-revision check applies to inserts after UP, not to old rows.
