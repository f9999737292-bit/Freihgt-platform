# Controller decisions 0.1A-R2

Baseline `9f6077124ed2265fa33d64cac03c145c3ea3f6b7` on `origin/main` `69e704a10073eca7e32750e3d4598257a45f95ab`. J verdict recorded by the Controller: `PASS_ARCHITECTURE_WITH_CONTROLLER_DECISIONS`. These decisions freeze the design. They do not authorize implementation.

| ID | Decision |
| --- | --- |
| 001 | The migration concept is approved. No number is reserved. `000109` is not taken |
| 002 | A shared writer and reader lock protocol is required. The `FOR KEY SHARE` window is corrected in `LOCK_COMPATIBILITY_MATRIX.md` |
| 003 | Pinned evidence is immutable. A new document version does not revoke it. Revocation and supersession are explicit |
| 004 | Relationships are server-owned. A missing or unverified relationship fails closed. Document owner is not required to equal the carrier |
| 005 | Billing uses a dedicated nonprivileged login. `SET ROLE` from the shared `freight` login is not the control |
| 006 | Billing does not receive `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` |

`SECURITY DEFINER` is approved only for the function contract in this directory: migration-role owner, `search_path = pg_catalog`, no dynamic SQL, `REVOKE ALL FROM PUBLIC`, `EXECUTE` only for the billing login, no read of `documents.write_grant_spent` or `documents.document_create_idempotency`. Implementation of that function is not authorized.

## Shared action lock

Billing's definer, on the open billing transaction:

1. Locks the register and its items when this write already has a register.
2. Locks executions `FOR SHARE` in ascending id order.
3. Locks the current revision `FOR SHARE`.
4. Locks applicable actions `FOR SHARE` in ascending id order.
5. Reads the latest decision, the document, and the intent only after those locks return.
6. Holds the locks until commit or rollback.

The decision writer, which is not implemented in this change:

1. Locks the execution `FOR SHARE` or the stronger `FOR UPDATE` it already uses, in the same id order.
2. Locks the revision before the action.
3. Locks the action `FOR NO KEY UPDATE` before `INSERT` into `transport.transport_execution_pod_requirement_decisions`.
4. Re-reads the action and the revision after that lock returns.
5. Inserts the decision in that same transaction.

`validate_pod_requirement_decision_insert` selects the action and does not lock it. A direct `INSERT` therefore does not follow the protocol. A later migration, number not reserved, adds `FOR NO KEY UPDATE` of the action inside that trigger only after the execution lock order is preserved. Until that trigger exists, an unlocked insert is an open phantom. `DECISION_WRITER_RUNTIME_IMPLEMENTATION_ALLOWED=NO`.

Under READ COMMITTED, the statement that obtains the lock sees the committed row after it stops waiting. The design does not use a snapshot fetched before that wait.

## Dedicated login

The role is a login, not a `NOLOGIN` member of `freight`. Attributes: `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`. It is not a member of `freight`, `freight_migrations`, `shipment_runtime`, `document_runtime`, or `company_runtime`, and it has no `ADMIN` option on any role. `SET ROLE` to those roles fails. `NOINHERIT` means a mistaken membership would not apply unless `SET ROLE` succeeded, and that membership is forbidden.

The function owner is the migration role. The login is not the owner. The login cannot become the owner. It receives `EXECUTE` on the new function and no `EXECUTE` on `transport.pod_completed_delivery_evidence_exists`.

It does not receive `SELECT` on `documents.pod_delivery_action_evidence`, `documents.pod_delivery_action_upload_intent`, `transport.transport_executions`, `transport.transport_execution_revisions`, `transport.transport_execution_actions`, or `transport.transport_execution_pod_requirement_decisions`. Those reads stay inside the definer.

Legacy repository SQL still has to run with the flag off. The login therefore needs, and only needs, what those statements already use:

- `USAGE` on schema `billing`, plus `SELECT`, `INSERT`, `UPDATE`, and `DELETE` on the billing tables the repository already writes: `freight_settlements`, `settlement_accessorials`, `settlement_disputes`, `settlement_audit_events`, `billing_registers`, `billing_register_items`, `billing_register_audit_events`, `closing_document_packages`, `invoices`, `acts`, `vat_invoices`, `upd_documents`, `freight_cost_outbox`.
- `SELECT` on `billing.payment_obligations` for the existing lookup.
- `SELECT` on `transport.shipments`, `transport.transport_orders`, and `transport.transport_order_rate_snapshots`.
- `SELECT` on `rfx.rfx_award_transport_orders`.
- `SELECT` on `documents.documents` for the legacy POD existence check and the evidence-document link check. This is not `SELECT` on the evidence table.
- `SELECT` on `core.companies`, `core.company_memberships`, `core.user_roles`, and `core.roles` for the existing actor lookup.

Table `SELECT` is not row isolation. The legacy statements still carry their current `tenant_id` predicates. That grant is a residual oracle for rows the statement forgets to filter. It is not a grant to read another tenant's evidence, and it is not membership in `freight`. RLS is not added. The protected path does not use these selects as authority.

No database or schema is owned by the login. No grant option is given. The login cannot grant itself a wider right because it is not `CREATEROLE`, not superuser, and not the table owner.

The pool uses this login as `current_user` for the whole checkout. It does not `SET ROLE`. Returning a connection with any other `current_user` is a pool defect. Credentials are supplied by the Controller outside this repository. This change writes no secret and does not change staging or production. Rotation is a new secret, a restart of the billing pool, then removal of the old password. Rollback points the pool back only by a Controller change of the secret. It does not add the login to `freight`.

Order later: create the role and the legacy grants, prove the negative privilege checks, switch the billing DSN under a separate GO, then install the definer, then wire the five paths. Reverse that order to roll back. The flag stays off through all of those steps until a further GO.

## Function contract

Not executable here:

```sql
CREATE FUNCTION billing.pod_financial_authority(
    p_actor_tenant uuid,
    p_actor_company uuid,
    p_actor_kind text,
    p_shipment_id uuid
) RETURNS TABLE (
    covered boolean,
    deny_code text
)
LANGUAGE sql
SECURITY DEFINER
SET search_path = pg_catalog
```

The body, when it is later written, is static SQL with schema-qualified names. Arguments are the server-verified actor from the billing process, not client ownership pins. Nil ids, an actor kind other than `BUYER` or `CARRIER`, an unknown shipment, and a failed relationship all return the same `deny_code` of `POD_AUTHORITY_DENIED` and `covered = false`. The return has no other tenant id, company id, or document id. `covered` is true only when the actor was admitted and every mandatory action passed the in-lock read. Optional and unbound shipments return `covered = false` and a null `deny_code`.

`REVOKE ALL ON FUNCTION billing.pod_financial_authority(uuid, uuid, text, uuid) FROM PUBLIC`. `GRANT EXECUTE` to the billing login only.

## Cross-tenant carrier

The protected read does not call `LoadShipmentContext`. It loads `transport.shipments` by `id` inside the definer. The shipment tenant is that row's `tenant_id`. The execution is `transport.transport_execution_active_shipments` for that pair, or the participant key `(execution_id, shipment_tenant_id, shipment_id, cargo_id)` when the slot is present. A carrier is admitted only when `p_actor_tenant` equals `transport.transport_executions.operating_tenant_id` and `p_actor_company` equals `transport.transport_executions.carrier_company_id` for that execution. A buyer is admitted only when `p_actor_tenant` equals the shipment tenant and `p_actor_company` equals `buyer_company_id` on the snapshot or award row whose `tenant_id` is the shipment tenant. No other shipment columns are returned. Absence and rejection use the same deny code.

## Pinned evidence

`documents.pod_delivery_action_evidence` stays immutable. A later `document_versions` row does not revoke the pinned `document_version_id` and `document_file_id`. That newer version is audit history, not a loss of eligibility.

Explicit revocation is one of: document status `REJECTED`, `ARCHIVED`, or `CANCELLED`; `deleted_at` not null; intent status other than `completed`; revision not `ACTIVE`; revision-action membership `SUPERSEDED`; a newer decision, read after the action lock, that is `UNKNOWN` or that changes the mandatory result. Supersession is that newer decision or that new active revision. It is not a new file version.

`documents.documents.owner_company_id` must equal `documents.pod_delivery_action_evidence.owner_company_id`. Inequality is deny. Equality with `transport.transport_executions.carrier_company_id` is not required.

Supported financial relationships are only the snapshot or award buyer, and the execution carrier reached through the active shipment slot or the participant key. `author_driver_id`, `author_company_id`, and `transport.shipments.shipper_company_id` are not financial authority. A scenario that needs one of those is unsupported. No relationship table is invented for it.

## Five paths

With the protected flag on, each of settlement create, add item, include settlement, include in register, and register close fails closed when the context has no recheck. The covered bit is the function result after the locks, and it replaces `Admission.Covers` from the first Admit. Empty, unknown, and unsupported document statuses deny. The legacy `HasPOD` query cannot satisfy a mandatory action. With the flag off, the current repository statements and the legacy POD boolean stay as they are. Pricing and VAT functions are unchanged.

## Stages, not started

| Stage | Scope | Depends on |
| --- | --- | --- |
| A2G2-0.1B1 Dedicated Billing Login and Legacy Privileges | Billing login and the legacy grants above. No evidence select. No `000108` execute. Detail in `A2G2_0_1B1_IMPLEMENTATION_CONTRACT.md` | Controller secret GO. No Agent C code |
| A2G2-0.1B2 Shared Writer Lock Contract and SQL Authority | Definer plus the decision-insert action lock | Agent C owns the decision trigger. Agent B's status update already takes `FOR NO KEY UPDATE` and needs no new writer for the lock to conflict. Agent A owns GRANT-018 HTTP, which this stage does not implement |
| A2G2-0.1B3 Five-Path Transactional Billing Integration | Five billing paths use the definer on the open transaction and fail closed without a bound context | B1 and B2 |
| A2G2-0.1C Full PostgreSQL Security and Concurrency Acceptance | PostgreSQL tests A2G2-001..045 and B1-001..020 | B3. Still not GRANT-018 |

Migration numbers are assigned later, in that order. This document does not reserve them.
