# Restricted decision writer function

Design only. No function is created. `WRITER_FUNCTION_IMPLEMENTATION_ALLOWED=NO`.

## Why the invoker trigger is not enough

`transport.validate_pod_requirement_decision_insert` is a `BEFORE INSERT` function. It is not `SECURITY DEFINER` (`000098` lines 119–122). It runs only when a session is already allowed to `INSERT`. It therefore cannot deny direct `INSERT`. It also locks nothing, and a `FOR EACH ROW` body follows the order of the inserted rows.

A security-invoker trigger that takes `FOR NO KEY UPDATE` would still leave `INSERT` granted to the caller. Decision C-004 requires the database to deny that direct write. Privilege revocation does that. The function then needs a role that still has `INSERT`. That role must not be the runtime login. The function therefore has to run as its owner.

`SECURITY DEFINER` is required for this shape. It is not adopted as a default. The contract below is the minimum submitted for a separate security review. This freeze does not approve that review.

## Proposed function

Name, not created: `transport.insert_pod_requirement_decision`.

| Property | Contract |
| --- | --- |
| Security context | `SECURITY DEFINER`, pending the separate review |
| Owner | `freight_migrations`, which is `NOLOGIN` and not the runtime login (`000103` lines 17–18). Not `shipment_runtime`. Not the shared `freight` login |
| Caller | The future dedicated shipment login only |
| `search_path` | `pg_catalog` |
| Names | Schema-qualified: `transport.transport_executions`, `transport.transport_execution_revisions`, `transport.transport_execution_actions`, `transport.transport_execution_stops`, `transport.transport_execution_pod_requirement_decisions`, `transport.transport_execution_commands` |
| Dynamic SQL | none |
| `PUBLIC` | `REVOKE ALL` on the function from `PUBLIC` |
| Runtime | `GRANT EXECUTE` to the dedicated login only. No `EXECUTE` for `document_runtime`, `company_runtime`, or a billing login |
| Direct `INSERT` | `REVOKE INSERT` from the login, from `shipment_runtime`, and from `PUBLIC`. Today `shipment_runtime` already has only `SELECT` (`000105` line 58) |
| `UPDATE` and `DELETE` | Revoked from the login. The existing immutability triggers still raise `POD_REQUIREMENT_DECISION_IMMUTABLE` for any session that can reach the table (`000098` lines 99–117), including the function owner, until that owner disables the trigger |
| Structural checks | The function applies the same pin, stop, revision, and supersedes checks as `000098` lines 136–182 before it inserts |
| Append-only | The function inserts one new row. It does not `UPDATE` or `DELETE` |

The owner must be able to `INSERT` the decision row and to lock the parent rows. `freight_migrations` does not have that `INSERT` today. A later migration may grant it to `freight_migrations` only. That grant is part of the security review. It is not a grant to the login.

If the table owner remains the shared `freight` login, the owner can still insert directly and can disable triggers. Decision C-006 moves the runtime identity off that login. It does not make the owner safe. The owner stays outside the trust boundary.

## Arguments the caller may pass

The caller may pass execution id, action id, an optional expected current version, an optional supersedes id, the decision payload, an idempotency key, and a request SHA-256. Those values are claims, not authority.

The function locks the execution and reads `operating_tenant_id` and `carrier_company_id` from that row (`000088` lines 10–16). A caller-supplied tenant that differs is denied. A caller-supplied company that differs from `carrier_company_id` is denied. The action's `shipment_tenant_id` is read from the locked action, not from the caller. There is no `current_setting('app.tenant_id')` on this path, and none is added.

Company relationship rows are not re-read here. A missing relationship remains the activation contract's fail-closed rule. This function does not treat a caller company id as a relationship.

## Uniform deny

Authority failures use one SQLSTATE `42501` and one message `POD_REQUIREMENT_WRITER_DENIED`. The message does not say whether the tenant, the company, the execution, the revision, or the action was the mismatch. Structural pin failures keep the existing names `POD_REQUIREMENT_SUBJECT_MISMATCH`, `POD_REQUIREMENT_REVISION_MISMATCH`, and `POD_REQUIREMENT_SUPERSEDES_INVALID`, because those names already exist on main.

## One call, one decision, one transaction

The function inserts one decision row and then returns. A second call in the same transaction is denied before it locks another action.

The decision table has no transaction marker. Enforcing the second call requires a new table that the login cannot delete, for example a later `transport.pod_requirement_writer_xact` whose primary key is the current transaction id, inserted by the owner at the start of the function. That table is a proposal. It does not exist. No migration number is reserved. A session GUC or a temporary table is not the control: the same login can change a GUC and can drop its own temporary table.

Until that marker exists, one-call-per-transaction is a convention. Decision C-004 does not accept a convention. DWL-0.1B2 therefore includes the marker or it does not close J-DWL-MED-002.

## Version and replay

After the action lock, a new statement reads `COALESCE(MAX(decision_version), 0)` for the locked operating tenant and action. The inserted version is that value plus one. The unique key `(operating_tenant_id, execution_action_id, decision_version)` stays the backstop (`000098` lines 51–52).

If the caller passed an expected current version and it is not that max, the function raises `POD_REQUIREMENT_VERSION_CONFLICT` and the transaction rolls back. No decision row remains.

`KNOWN` also requires the locked revision `status` to be `ACTIVE`. `UNKNOWN` stays valid without a revision, which is what the existing check allows (`000098` lines 61–68). Historical rows are not updated when a revision later becomes `SUPERSEDED`.

`supersedes_decision_id` stays optional. When it is present, it must be the row that holds the max version, for the same tenant and action. When it is absent, the new row is still max plus one. The column is not an evidence-revocation mechanism.

Idempotency uses the existing `transport.transport_execution_commands` unique key `(operating_tenant_id, idempotency_key)` (`000089` lines 9–18). The decision table has no idempotency column. `CONTRACT_GAP` for a dedicated decision idempotency column is closed only by reusing this existing key, with these rules:

- The key is unique for the operating tenant across every command, because `command_name` is not part of the unique key.
- Same key, same `command_name`, same `request_sha256`: return the stored `result_json` and do not insert a second decision.
- Same key and a different hash, or a different `command_name`: raise a conflict and roll back.
- The command row is inserted only after the locks and the version check, in the same transaction as the decision. Rollback removes both.

A retry after `40P01` is a new transaction with the same key. The function does not catch the deadlock and continue. See `GLOBAL_TRANSACTION_LOCK_ORDER.md`.
