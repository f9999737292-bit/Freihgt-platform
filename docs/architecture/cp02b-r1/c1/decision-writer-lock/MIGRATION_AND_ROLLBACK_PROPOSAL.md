# Migration and rollback proposal

`MIGRATION_REQUIRED=YES` before a product decision writer or a billing reader that depends on the action lock. `MIGRATION_NUMBER_RESERVED=NO`. This discovery does not create a file and does not choose `000109` or any other number. `NEW_MIGRATIONS_CREATED=NO`.

`MIGRATION_HEAD` stays `000108`. `E2E_SCHEMA_PIN` stays 108 until a later implementation changes both together. This proposal does not edit the pin.

## Future UP

Decision C-001 replaces the earlier plan to grant `INSERT` to `shipment_runtime` and to put the lock only in the invoker trigger. The future UP, still unnumbered, does this instead:

Create `transport.insert_pod_requirement_decision` as `SECURITY DEFINER`, owned by `freight_migrations`, with `search_path = pg_catalog`, fully qualified names, and no dynamic SQL. `REVOKE ALL` from `PUBLIC`. `GRANT EXECUTE` only to the dedicated shipment login. Do not grant `INSERT` to that login or to `shipment_runtime`. Grant `INSERT` on the decision table to `freight_migrations` only if the security review accepts that owner privilege. Add the owner-only transaction-marker table in the same migration. Keep `transport.validate_pod_requirement_decision_insert` as the structural check, and extend it so a session that still has `INSERT` also takes the execution, revision, and action locks before the existing checks. Do not mark that trigger `ENABLE ALWAYS`.

The function body, still not created:

1. Inserts the owner-only transaction marker and stops if this transaction already has one.
2. Loads the action, stop, and revision.
3. Locks the execution `FOR SHARE` by `(id, operating_tenant_id)` before it locks the action.
4. Locks the revision `FOR SHARE` when `execution_revision_id` is not null.
5. Locks the action `FOR NO KEY UPDATE`.
6. Re-reads those rows in new statements and then runs the current mismatch checks.
7. For `KNOWN`, rejects a revision whose `status` is not `ACTIVE`.
8. Inserts `decision_version` equal to one plus the max version already committed for that tenant and action.
9. Leaves the update and delete immutability triggers in place.

No `INSERT` for `document_runtime`, `company_runtime`, the billing login, or the shipment login. No `EXECUTE` change for `transport.pod_completed_delivery_evidence_exists`. No `ENABLE ALWAYS`. The dedicated login itself is DWL-0.1B1 and is not created by the writer migration.

Do not `ALTER OWNER` of the function to `shipment_runtime`.

The change is `CREATE OR REPLACE FUNCTION`. It does not rewrite the table and does not need a backfill. Historical rows stay valid. The partial unique revision index stays as it is.

`CREATE OR REPLACE FUNCTION` takes a lock on the function. It does not take `ACCESS EXCLUSIVE` on the decision table for a table rewrite. Concurrent inserts wait only if they need to execute the function being replaced. Deploy the migration before starting a process that inserts decisions. Do not apply it to staging or production from this discovery.

## Future DOWN

Drop `transport.insert_pod_requirement_decision` and the transaction-marker table. `REVOKE INSERT` on the decision table from `freight_migrations` if UP granted it. Restore `transport.validate_pod_requirement_decision_insert` to the `000098` body. Leave the immutability triggers in place.

DOWN is safe only while no application depends on the action lock. Agent G must not enable the billing reader until UP is applied, and must disable that reader before DOWN.

## UP-DOWN-UP

1. Apply UP on a disposable database.
2. As the dedicated login, `EXECUTE` one valid decision and observe the wait against a concurrent `FOR SHARE` on the action. Confirm direct `INSERT` fails.
3. Apply DOWN. Confirm `EXECUTE` fails because the function is gone, and direct `INSERT` still fails.
4. Apply UP again. Repeat the single-call insert.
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
