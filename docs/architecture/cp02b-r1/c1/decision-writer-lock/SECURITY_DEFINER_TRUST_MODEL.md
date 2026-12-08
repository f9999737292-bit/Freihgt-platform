# Security definer trust model

Review package only. The function is not created. `SECURITY_DEFINER_IMPLEMENTED=NO`.

## Three identities

| Identity | What it is | Use in the writer |
| --- | --- | --- |
| Session identity | `session_user`. The role that opened the connection | After cutover this is the dedicated shipment login. It is the only role that receives `EXECUTE` |
| Effective role | `current_user`. Inside a `SECURITY DEFINER` function this becomes the function owner for the duration of the call | Owner is `freight_migrations`. `current_user` is not the application and is not a tenant. The function must not authorize from it |
| Application actor | An argument such as a user id or a company id | Untrusted. It is stored for audit only when it matches a server-owned row. It never selects the tenant |

PostgreSQL changes `current_user` to the owner for the body of a definer function. `session_user` stays the connected role. A check written as `current_user = shipment_login` is false inside the function even for a legitimate call. A check written as `current_user = freight_migrations` is true for every caller who can execute it, including a caller who supplied a forged tenant. Neither check is tenant authority.

## Authority that is trusted

The locked `transport.transport_executions` row supplies `operating_tenant_id` and `carrier_company_id` (`000088` lines 10–16). The locked action supplies `shipment_tenant_id`. If any caller argument differs, the function raises one code, `POD_REQUIREMENT_WRITER_DENIED`, and rolls back. The arguments are not read from `current_setting`. There is no application GUC on this path.

There is no row security policy on the execution, action, or decision tables. The structural trigger checks pins. It does not prove that the connected role is allowed to see that tenant. A login that holds `EXECUTE` and whose function can lock any execution can still name another tenant's execution if it passes that row's own tenant. That is the existing `shipment_runtime` `UPDATE` limitation. The definer does not remove it. The separate security review has to decide whether that remains accepted.

## Privileges

| Object | Owner, `freight_migrations` | Dedicated login |
| --- | --- | --- |
| Function | owns it | `EXECUTE` only |
| Decision table | `INSERT` only if the security review grants it. Not granted today | no `INSERT`, no `UPDATE`, no `DELETE` |
| Execution, revision, action | the locks require `UPDATE` on those tables, which this role does not have today | no new grant. Existing legacy grants are DWL-0.1B1 and are not this function's `INSERT` |
| `PUBLIC` | `REVOKE ALL` on the function | no execute through `PUBLIC` |

Direct `INSERT` fails for the login before any trigger. `UPDATE` and `DELETE` fail the same way, and the immutability triggers still reject them for the owner until the owner disables the triggers. The owner can disable triggers. The login cannot.

## Bypass by a supplied context

Passing `operating_tenant_id` or a company id does not select a different security context. The function ignores those values as authority. Setting `app.tenant_id`, `role`, or `search_path` in the session does not change the locked row. `search_path` on the function is `pg_catalog`, so an unqualified name cannot be captured. Every table reference is schema-qualified.

A superuser, or a role that can `SET ROLE freight_migrations`, is outside this boundary. The dedicated login is `NOINHERIT` and is not a member of that role, so `SET ROLE` fails. `current_user` inside the function is still not used as the caller's identity.
