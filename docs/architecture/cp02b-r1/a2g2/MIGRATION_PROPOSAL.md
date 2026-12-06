# Migration proposal

Current head on `origin/main` is `000108_pod_completed_delivery_evidence_authority`. E2E `standSchemaVersion` is `108`. This discovery creates no migration file and reserves no number. The Controller assigns the number after the other agents' migrations are known. `000109` is not taken by this document.

## Required later change

One UP migration, applied only after a Controller GO:

- Create the billing login described in `CONTROLLER_DECISIONS_0_1A_R2.md`. `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`. No membership in `freight` or the runtime owner roles. Legacy table grants are only the statements the repository already runs. No `SELECT` on evidence, intent, executions, revisions, actions, or decisions.
- Create the execute-only definer. Owner is the migration role. `search_path = pg_catalog`. The body locks and reads the tables named in the authority document. It does not grant SELECT on those tables.
- `REVOKE ALL ON FUNCTION ... FROM PUBLIC`.
- `GRANT EXECUTE` to the billing role only.
- Do not grant `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` to the billing login. A separate later change, still unnumbered, adds `FOR NO KEY UPDATE` of the action inside the decision insert trigger. That writer change is not this function and is not implemented.
- Do not enable RLS in this migration. Do not alter `000108`.
- No new index is required for correctness. The existing evidence subject index and decision version unique key are the lookup paths. An index is added only if the implementation plan measures a sequential scan, and that index is a separate Controller decision.

## DOWN

- `REVOKE EXECUTE` from the billing role.
- `DROP FUNCTION`.
- `DROP ROLE` only when no other object depends on it.
- Do not drop evidence, documents, or executions.

## Validation

Apply UP on a database migrated through `000108`, call the function as the billing role inside a transaction, confirm deny and allow fixtures, then DOWN, then UP again. Confirm `shipment_runtime` still has its existing execute grant on `000108` and the billing role does not. Confirm PUBLIC has no execute. Confirm the billing role's `has_table_privilege` is false for `documents.pod_delivery_action_evidence` and `transport.transport_executions`.

## Compatibility and order

The function is unused while the flag is off, so applying UP does not change settlement, register, pricing, or VAT behavior. Deployment order is migrate, then a later GO before the flag can be set. Rollback order is flag off, application back to `UnavailableAuthority`, then DOWN. DOWN while a process still calls the function makes that call fail closed, which is acceptable only after the flag is off.

PR #429 and PR #430 do not add a platform migration on `main`. If either merges a migration first, this proposal is renumbered. It is not applied beside them in this stage.

Existing RLS on `documents.write_grant_spent` and `documents.document_create_idempotency` is unchanged. The definer owner bypasses RLS on purpose and must not read those two tables.
