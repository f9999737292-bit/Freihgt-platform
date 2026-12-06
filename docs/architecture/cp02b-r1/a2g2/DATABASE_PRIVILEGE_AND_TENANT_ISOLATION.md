# Database privilege and tenant isolation

No GRANT, REVOKE, or role is applied by this discovery. `000103` states that login `freight` remains the shared login until a later role split, and that the activation gate refuses to install while that login can bypass grants. Roles created in migrations are `freight_migrations`, `company_runtime`, `shipment_runtime`, and `document_runtime`. All are `NOLOGIN`, `NOSUPERUSER`, `NOBYPASSRLS`. There is no billing runtime role.

RLS in the migrations through `000108` is on `documents.write_grant_spent` and `documents.document_create_idempotency` only. Evidence, documents, executions, and billing tables have no row security policy.

`SECURITY BARRIER` stops a user qualifier from running before the view's predicate. It does not decide which tenant a role may see. A barrier view with a wrong predicate is still a cross-tenant read. This design does not treat the barrier flag as isolation.

## Option A — dedicated role with restricted SELECT

A `NOLOGIN NOBYPASSRLS NOSUPERUSER NOINHERIT` role would receive column SELECT on the inventory tables. PostgreSQL `SELECT FOR SHARE` and `FOR UPDATE` also require UPDATE on the table, so a SELECT-only role cannot lock the document, intent, revision, or execution. Under READ COMMITTED the stale window in `TRANSACTION_LOCK_ORDER.md` stays open.

Column SELECT without a row predicate lets the role read every tenant. RLS could filter rows, but a single `app.tenant` setting cannot express a buyer in the shipment tenant and a carrier in the operating tenant at the same time. A policy would have to encode the buyer and carrier rules. That policy is the authority, and a bug in it is an oracle. The shared `freight` login, if it owns the tables or is superuser, bypasses the grants. Pool `SET ROLE` without a guaranteed `RESET ROLE` leaks the role to the next request.

Not recommended as the sole control.

## Option B — views and row enforcement

A security-invoker view is limited by the caller's grants and RLS, so it has the same holes as option A. A security-definer view owned by the migration owner reads past the caller's grants. Isolation is then only the view `WHERE`. `SECURITY BARRIER` is necessary on that view so the caller's extra predicates cannot probe hidden rows, and it is still not sufficient: the view must contain the full buyer, carrier, pin, revision, decision, intent, document, version, and file predicate. Broad SELECT on `documents` or `transport` is not granted. Rollback of a view is a migration DOWN. The view still cannot take row locks unless the owner function or the caller has UPDATE.

Not recommended as the sole control.

## Option C — existing 000108 contract

`transport.pod_completed_delivery_evidence_exists` is already the shipment authority. `REVOKE ALL FROM PUBLIC`. `GRANT EXECUTE` to `shipment_runtime` only. It requires the caller to have locked the execution in the same transaction so `xmax` equals `pg_current_xact_id_if_assigned()`. `000108` says a principal that already has UPDATE on every execution can lock another tenant's row, and the tables have no RLS. Billing does not have that UPDATE, and must not receive `EXECUTE` on this function. `SET ROLE shipment_runtime` would also inherit shipment's other grants from `000105`, including SELECT on all of `documents.documents`. That is not least privilege and it is not a billing tenant boundary.

Not approved for billing.

## Recommended model

A new execute-only function, owned by the migration role, `SECURITY DEFINER`, `search_path = pg_catalog`, `VOLATILE`. The function name and migration number are not chosen here.

The billing session uses a new `NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS` role. The billing pool's login is that role, or a login that has no ownership and no superuser and can only `SET ROLE` to it inside the checked-out connection, with `RESET ROLE` before the connection returns to the pool. The shared `freight` owner login must not be the billing session. Until that split exists, grants do not constrain billing, because `000103` already records that the shared login can bypass grants.

The function:

- Runs only on the querier passed from the open billing transaction.
- Does not read `current_setting` or `xmax` as a tenant proof.
- Resolves shipment tenant, operating tenant, buyer, and carrier from the tables in the authority document.
- Locks mutable parent rows in the order in `TRANSACTION_LOCK_ORDER.md` before it returns success. Those locks are held by the caller's transaction. Billing does not receive UPDATE on the locked tables.
- Returns the pins and the covered bit, or a deny. It does not write billing rows.
- `REVOKE ALL FROM PUBLIC`. `GRANT EXECUTE` to the billing role only. No SELECT grant on `documents` or `transport` to that role. No `EXECUTE` on `transport.pod_completed_delivery_evidence_exists`.

Cross-tenant carrier billing is the function's predicate, not a bypass of RLS. PUBLIC has no execute. A second pool connection is not used. Rollback of the billing transaction releases the locks taken inside the function.

DOWN drops the execute grant and the function, then the role if nothing else depends on it. The flag is turned off before DOWN. This discovery does not write that SQL into a migration file.
