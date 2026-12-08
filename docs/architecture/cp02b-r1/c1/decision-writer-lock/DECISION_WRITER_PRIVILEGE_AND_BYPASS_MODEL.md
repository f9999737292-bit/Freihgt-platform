# Decision writer privilege and bypass model

No role, grant, or owner is changed by this discovery.

## Roles that exist

| Role | Attributes on main | Decision-table privilege | Reference |
| --- | --- | --- | --- |
| `shipment_runtime` | `NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS` | `SELECT` only | `000103` lines 31–32 and 46–48; `000105` line 58 |
| `document_runtime` | `NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS` | none found | `000106` lines 14–15. Grants are `documents.write_grant_spent` and, in `000107`, `documents.document_create_idempotency` |
| `freight_migrations` | `NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS` | no `INSERT` grant on the decision table. Can own functions it creates | `000103` lines 17–18 |
| `company_runtime` | same restricted attributes | no decision grant found | `000103` lines 24–25 |
| Shared `freight` login | not replaced. `000103` lines 7–8 and `000104` lines 6–8 say this login remains until a later role split | not given a named grant on the decision table. The migration runner that executed `CREATE TABLE` owns the table and therefore has owner rights | those comments |

`000105` does not grant `INSERT`, `UPDATE`, or `DELETE` on `transport.transport_execution_pod_requirement_decisions` to `shipment_runtime`. No other migration grants those verbs on that table. `DECISION_INSERT` for `shipment_runtime` is denied today by privilege, before the insert trigger runs.

`shipment_runtime` does have `UPDATE` on `transport.transport_executions` (`000103` line 1225) and on `transport.transport_execution_actions` (`000104` line 21). A future `INSERT` grant would let it lock those rows. The A2C limitation remains: that `UPDATE` is not tenant-scoped. There is no row security policy on executions, actions, or the decision table. A compromised `shipment_runtime` can name another tenant's action if the pins match the trigger checks. The trigger checks structural equality. It does not read `current_setting('app.tenant_id')`. Copying the document-idempotency policy onto this table is not proposed here.

## What can skip a normal trigger

| Mechanism | `shipment_runtime` | `document_runtime` | Table owner / superuser |
| --- | --- | --- | --- |
| `INSERT` without the lock, trigger enabled | no `INSERT` privilege | no privilege | owner can insert |
| `ALTER TABLE ... DISABLE TRIGGER` | not owner | not owner | owner can |
| `session_replication_role = replica` | `NOSUPERUSER`. PostgreSQL requires a superuser for that setting | `NOSUPERUSER` | superuser can. Triggers that are not `ENABLE ALWAYS` do not fire. `000098` does not create `ENABLE ALWAYS` triggers |
| Replace `validate_pod_requirement_decision_insert` | not owner of the function | not owner | function owner can |
| `SECURITY DEFINER` inside the current function | the function is not `SECURITY DEFINER` | same | a later definer owned by the migration role would run as that owner. This discovery does not add one |
| Direct SQL as the shared login | the application login is still `freight` until role separation | document path is a different role | if `freight` owns the table or is superuser, it is outside the runtime-role boundary |

`RUNTIME_ROLE_TRIGGER_BYPASS_RISK=NO` for `shipment_runtime` and `document_runtime` while they stay `NOSUPERUSER`, `NOREPLICATION`, and non-owners. That statement is about disabling the trigger. It is not a statement that `shipment_runtime` is a tenant boundary.

`SHARED_FREIGHT_LOGIN_DEPENDENCY=YES`. Database enforcement does not apply to a superuser or to the table owner. `000103` already records that the shared login can bypass grants and that the activation enforcement gate refuses to install while that is true. The same dependency applies here. Role separation is a precondition for treating the trigger as closed against the application login. It is not implemented in this discovery.

## Trust boundary

Inside the boundary: a non-owner, non-superuser runtime role, with triggers enabled, with `INSERT` granted only to `shipment_runtime`, and with the `BEFORE INSERT` trigger locking execution, revision, and action before validation.

Outside the boundary: superuser, the table owner, a migration administrator, and any session that disables the trigger or sets `session_replication_role` to `replica`. Those sessions are trusted operators. The trigger is not a control against them.

`document_runtime` stays outside the writer set. It does not receive `INSERT` on the decision table. Billing does not receive `INSERT`, `UPDATE`, or `EXECUTE` on `transport.pod_completed_delivery_evidence_exists`.

## Tenant isolation the trigger already has

`validate_pod_requirement_decision_insert` rejects an action whose stop, shipment, or cargo differs, a stop whose execution or operating tenant differs, and a revision whose execution or operating tenant differs (`000098` lines 136–167). That is the current cross-tenant structural check.

It does not lock the parent rows, does not require an active revision, and does not consult active-shipment or participant tables. `TENANT_ISOLATION_DESIGNED=STRUCTURAL_TRIGGER_PLUS_FUTURE_LOCKS`. Row security is not the designed mechanism for this table.

A future `INSERT` grant to `shipment_runtime` must be in the same migration as the locking trigger. Granting `INSERT` first would open an unlocked writer for that role.
