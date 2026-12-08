# B1A dedicated login privilege matrix

This is the proposed matrix for a later B1B migration. Nothing in this file is granted. No migration number is reserved.

Labels:

| Principal | Label | Status |
| --- | --- | --- |
| Billing API | `billing_runtime` | Decision 005 label. Not created |
| Outbox worker | `billing_outbox_worker` | Proposed only if the controller accepts option A. Not created |
| Restricted authority owner | `freight_migrations` | Existing `NOLOGIN` role. Function owner. Not a new role |
| Migration owner | `freight_migrations` | Same existing role. Owns the later migration objects |

Decision 005 attributes for `billing_runtime` stay in force: `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`. The login does not own the database, schema `billing`, or any table.

## Attributes

| Principal | LOGIN | INHERIT | Membership |
| --- | --- | --- | --- |
| `billing_runtime` | `LOGIN` | `NOINHERIT` | No membership in `freight`, `freight_migrations`, `shipment_runtime`, `document_runtime`, `company_runtime`, or `billing_outbox_worker`. No `ADMIN` option |
| `billing_outbox_worker` | `LOGIN` | `NOINHERIT` | No membership in `billing_runtime`, `freight`, `freight_migrations`, `shipment_runtime`, `document_runtime`, or `company_runtime`. No `ADMIN` option |
| `freight_migrations` | `NOLOGIN` | `NOINHERIT` | Existing memberships unchanged. Billing principals are not added |

`SET ROLE freight` and `SET ROLE freight_migrations` fail for both logins. Neither login can `SET ROLE` to the other.

## Schema USAGE

| Schema | `billing_runtime` | `billing_outbox_worker` |
| --- | --- | --- |
| `billing` | `USAGE`, proposed | `USAGE` limited to resolving `freight_cost_outbox`, proposed |
| `transport`, `rfx`, `documents`, `core` | `USAGE` only to execute the named functions, proposed, **not approved** | None |
| `pg_catalog` | Default | Default |

`USAGE` is not approval of table `SELECT`. `CROSS_SCHEMA_GRANTS_APPROVED=NO`.

## billing_runtime table privileges

Proposed, not granted. Columns are the ones named by the family statements. `RETURNING` requires `SELECT` on the returned columns.

| Table | SELECT | INSERT | UPDATE | DELETE |
| --- | --- | --- | --- | --- |
| `billing.freight_settlements` | Q-B-01 column list plus `deleted_at` | Q-B-02 insert columns | `status`, `service_accepted_at`, `service_accepted_by`, `updated_at`, `version`, `billing_register_id`, `billing_register_item_id`, `billing_link_revision`, `approved_accessorial_total`, `total_without_vat`, `vat_amount`, `total_with_vat` | None |
| `billing.settlement_accessorials` | Q-B-04 select list | Q-B-04 insert columns | `status`, `updated_at` | None |
| `billing.settlement_disputes` | `id`, `tenant_id`, `settlement_id`, `accessorial_id`, `reason`, `raised_by`, `raised_by_company_id`, `status`, `resolution_note`, `resolved_by`, `resolved_at`, `created_at`, `updated_at` | `tenant_id`, `settlement_id`, `accessorial_id`, `reason`, `raised_by`, `raised_by_company_id`, `status` | `status`, `resolution_note`, `resolved_by`, `resolved_at`, `updated_at` | None |
| `billing.settlement_audit_events` | None | `tenant_id`, `settlement_id`, `event_type`, `actor_user_id`, `actor_company_id`, `payload` | None | None |
| `billing.billing_registers` | Q-B-07 select list plus `deleted_at` | Q-B-07 insert columns | `total_without_vat`, `vat_amount`, `total_with_vat`, `status`, `version`, `updated_at`, `approved_at`, `approved_by` | None |
| `billing.billing_register_items` | Columns the item statements read | Columns the item inserts write | Columns the item updates assign | `DELETE` restricted to a row matched by `id`, `register_id`, and `tenant_id` |
| `billing.billing_register_audit_events` | None | `tenant_id`, `register_id`, `event_type`, `actor_user_id`, `actor_company_id`, `payload` | None | None |
| `billing.closing_document_packages` | Q-B-12 select list | `tenant_id`, `register_id`, `package_number`, `package_type`, `status` | None | None |
| `billing.invoices` | Q-B-13 select list | Q-B-13 insert columns | None | None |
| `billing.acts` | Q-B-14 select list | Q-B-14 insert columns | None | None |
| `billing.vat_invoices` | Q-B-15 select list | Q-B-15 insert columns | None | None |
| `billing.upd_documents` | Q-B-16 select list | Q-B-16 insert columns | None | None |
| `billing.payment_obligations` | `id`, `tenant_id`, `source_id`, `source_type`, `status`, `original_amount`, `paid_amount`, `outstanding_amount` | None | None | None |
| `billing.freight_cost_outbox` | None | `id`, `tenant_id`, `aggregate_type`, `aggregate_id`, `source_revision`, `event_type`, `schema_version`, `payload`, `status`, `attempts`, `available_at` | None | None |

No other `billing` table is in this matrix.

## billing_outbox_worker table privileges

Only if option A is accepted. Otherwise this row is not created.

| Table | SELECT | INSERT | UPDATE | DELETE |
| --- | --- | --- | --- | --- |
| `billing.freight_cost_outbox` | `id`, `tenant_id`, `aggregate_type`, `aggregate_id`, `source_revision`, `event_type`, `schema_version`, `payload`, `status`, `attempts`, `available_at`, `locked_at`, `locked_by`, `published_at`, `last_error_code`, `created_at` | None | `locked_at`, `locked_by`, `attempts`, `status`, `published_at`, `available_at`, `last_error_code` | None |

No privilege on any other table. No privilege on financial amount columns outside the outbox payload column, which is required to publish the event that the API already wrote.

## EXECUTE

| Function | `billing_runtime` | `billing_outbox_worker` | PUBLIC |
| --- | --- | --- | --- |
| `transport.billing_shipment_context(uuid, uuid, uuid)` | Proposed, not approved | None | Revoke |
| `transport.billing_order_pricing_version(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `transport.billing_rate_snapshot(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `rfx.billing_award_fallback(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `documents.billing_legacy_pod_exists(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `documents.billing_shipment_document_link(uuid, uuid, uuid)` | Proposed, not approved | None | Revoke |
| `transport.billing_shipment_status(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `core.billing_user_company_memberships(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `core.billing_user_role_codes(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `core.billing_company_active(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `core.billing_company_exists(uuid, uuid)` | Proposed, not approved | None | Revoke |
| `transport.pod_completed_delivery_evidence_exists(uuid, uuid, uuid, uuid, uuid, uuid)` | None | None | Stays revoked (`000108`) |

Function owner is `freight_migrations`. Owner `EXECUTE` is the owner's right and is not granted onward. The billing logins are not the owner.

If option B is later chosen instead of worker table `UPDATE`, `EXECUTE` on that outbox function goes to `billing_outbox_worker` only. `billing_runtime` does not receive it.

## Sequences

No billing statement in the 29 families calls `nextval`. Primary keys used by these statements default to `gen_random_uuid()`. No sequence privilege is proposed.

`EXECUTE` on `gen_random_uuid()` remains the existing `PUBLIC` execute in `pg_catalog`. This freeze does not revoke it and does not add a grant. A later revocation of that public execute would be a separate controller decision.

The only sequence found in the migration history for a nearby financial service is `freight_cost.charge_code_mapping_version_seq` (`000059`). Billing-register-service does not use it. It is not granted here.

## Forbidden privileges

Both logins, and the matrix as a whole, exclude:

| Privilege | Required state |
| --- | --- |
| `SUPERUSER` | Absent |
| `BYPASSRLS` | Absent |
| `CREATEDB`, `CREATEROLE`, `REPLICATION` | Absent |
| Ownership of protected tables, schema `billing`, or the database | Absent. `freight_migrations` remains the migration owner |
| Membership in `freight` | Absent |
| `SET ROLE freight` | Fails |
| `SET ROLE freight_migrations` | Fails |
| `CREATE` on schemas | Absent |
| `ALTER TABLE` | Absent |
| Disable or drop of triggers | Absent |
| `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` | Absent |
| Table `SELECT` on executions, revisions, actions, decisions, evidence, upload intent | Absent |
| `UPDATE` or `DELETE` on `documents.documents` and `transport.shipments` | Absent |
| Table-wide `SELECT` on `transport`, `rfx`, `documents`, or `core` | Absent |
| Blanket `GRANT ALL` | Absent |
| Shared-login fallback to `freight` | Absent. A missing billing DSN fails startup (`B1-018`, `B1-032`) |
| Worker `SELECT` on settlements, registers, items, closing documents, or obligations | Absent |

`freight_migrations` is not given to the billing process as a connection identity. The application pools use `billing_runtime` and, when the worker is enabled, `billing_outbox_worker`.

`EXACT_PRIVILEGE_MATRIX_DEFINED=YES` as this proposal. `DEDICATED_BILLING_LOGIN_CONTRACT=PROPOSED_NOT_IMPLEMENTED`.
