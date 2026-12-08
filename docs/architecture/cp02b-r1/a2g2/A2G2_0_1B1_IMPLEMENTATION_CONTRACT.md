# A2G2-0.1B1 implementation contract

Stage name: Dedicated Billing Login and Legacy Privileges.

This is the plan for the first implementation stage. It does not create a role, a grant, a secret, a migration, or a migration number. It does not implement `billing.pod_financial_authority` or the decision-insert lock. Agent C's writer trigger is out of scope. `BILLING_POD_PROTECTED_FLOW_ENABLED` stays off.

The role attributes are Decision 005, unchanged. The migration label proposed for that login is `billing_runtime`. A different spelling is a naming choice. The attributes are not a choice: `LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`, no membership and no `ADMIN` option on `freight`, `freight_migrations`, `shipment_runtime`, `document_runtime`, or `company_runtime`.

The login does not own the database, the `billing` schema, or any table. The function owner for the later definer remains the migration role. B1 does not create that function.

## What B1 may grant inside `billing`

These statements already run in `services/billing-register-service`. Grants are table-level only for tables this service writes or reads. No grant option.

| Table | Privilege | Why it is already required |
| --- | --- | --- |
| `billing.freight_settlements` | `SELECT`, `INSERT`, `UPDATE` | Settlement create, status, totals, register link |
| `billing.settlement_accessorials` | `SELECT`, `INSERT`, `UPDATE` | Accessorial rows and totals |
| `billing.settlement_disputes` | `SELECT`, `INSERT`, `UPDATE` | Dispute open and status |
| `billing.settlement_audit_events` | `INSERT` | `INSERT` in `freight_settlement_repository.go` and `billing_settlement_link_repository.go` |
| `billing.billing_registers` | `SELECT`, `INSERT`, `UPDATE` | Register create, status, totals. `ON CONFLICT` updates `updated_at` |
| `billing.billing_register_items` | `SELECT`, `INSERT`, `UPDATE`, `DELETE` | Add, include, and `DELETE` of an item |
| `billing.billing_register_audit_events` | `INSERT` | Register audit insert |
| `billing.closing_document_packages` | `SELECT`, `INSERT` | Package insert and read |
| `billing.invoices` | `SELECT`, `INSERT` | `closing_document_idempotent.go` |
| `billing.acts` | `SELECT`, `INSERT` | Same |
| `billing.vat_invoices` | `SELECT`, `INSERT` | Same |
| `billing.upd_documents` | `SELECT`, `INSERT` | Same |
| `billing.freight_cost_outbox` | `SELECT`, `INSERT`, `UPDATE` | Insert, `FOR UPDATE SKIP LOCKED`, claim, publish |
| `billing.payment_obligations` | `SELECT` on `id`, `tenant_id`, `source_id`, `source_type`, `status`, `original_amount`, `paid_amount`, `outstanding_amount` | Lookup by `source_type = 'BILLING_REGISTER'`. Production SQL does not insert or update this table |

`USAGE` on schema `billing` is required for those tables. Primary keys use `gen_random_uuid()`. No reviewed billing table used by this service takes `nextval`. B1 adds no sequence privilege. `EXECUTE` on application functions is not granted. `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` stays false.

## Cross-schema reads that still need a Controller grant decision

The flag-off statements below read another schema. Column-level `SELECT` does not establish row-level tenant isolation. A tenant predicate in the statement is not a privilege boundary. Table-wide `SELECT` is not approved. A broad cross-tenant `SELECT` is not approved. `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` and on the future billing authority function is not part of B1. These decisions stay open:

- `B1_CROSS_SCHEMA_COLUMN_GRANTS_APPROVED=NO`
- `B1_TABLE_WIDE_GRANTS_APPROVED=NO`
- `B1_BROAD_CROSS_TENANT_SELECT_APPROVED=NO`
- `B1_AUTHORITY_EXECUTE_GRANTS_APPROVED=NO`
- `B1_PRIVILEGE_REVIEW_REQUIRED=YES`

The list is `transport.shipments`, `transport.transport_orders`, `transport.transport_order_rate_snapshots`, `rfx.rfx_award_transport_orders`, `documents.documents`, and the core membership tables `core.companies`, `core.company_memberships`, `core.user_roles`, and `core.roles`. Naming them is not approval to grant them. B1 does not add RLS.

| Query | Columns the statement names | Open decision |
| --- | --- | --- |
| `LoadShipmentContext` shipment | `transport.shipments`: `id`, `transport_order_id`, `status`, `carrier_company_id`, `tenant_id`, `deleted_at` | Column `SELECT` or a later definer. Not a grant on executions |
| `GetShipmentStatus` | `transport.shipments.status`, plus `id`, `tenant_id`, `deleted_at` in the predicate | Same decision as the row above |
| Order pricing | `transport.transport_orders.pricing_model_version`, `id`, `tenant_id`, `deleted_at` | Column `SELECT` |
| Snapshot pricing | `transport.transport_order_rate_snapshots`: `id`, `buyer_company_id`, `carrier_company_id`, `total_amount`, `currency_code`, `pricing_source`, `award_link_id`, `transport_order_id`, `tenant_id` | Column `SELECT` |
| Award fallback | `rfx.rfx_award_transport_orders`: `id`, `buyer_company_id`, `carrier_company_id`, `amount`, `currency_code`, `tenant_id`, `transport_order_id` | Column `SELECT` |
| Legacy POD existence and evidence-link check | `documents.documents`: `id`, `tenant_id`, `related_entity_type`, `related_entity_id`, `document_type`, `deleted_at` | Column `SELECT` only. No `SELECT` on evidence, intent, versions, or files |
| Membership and company check | `core.companies`: `id`, `company_type`, `legal_name`, `tenant_id`, `deleted_at`, `status`. `core.company_memberships`: `tenant_id`, `user_id`, `company_id`, `deleted_at`, `status`. `core.user_roles`: `user_id`, `company_id`, `tenant_id`, `role_id`. `core.roles`: `id`, `code`, `deleted_at` | Column `SELECT` |

`USAGE` on `transport`, `rfx`, `documents`, and `core` is part of the same open decision. It is not granted by this document.

Denied regardless of that decision: `SELECT`, `INSERT`, `UPDATE`, and `DELETE` on `documents.pod_delivery_action_evidence`, `documents.pod_delivery_action_upload_intent`, `transport.transport_executions`, `transport.transport_execution_revisions`, `transport.transport_execution_actions`, and `transport.transport_execution_pod_requirement_decisions`. No `UPDATE` on `documents.documents`. No `UPDATE` on `transport.shipments`.

## Pool, credentials, rollout, rollback

The pool's `current_user` is `billing_runtime` for the whole checkout. The service does not `SET ROLE`. A connection whose `current_user` is anything else is not returned to a caller. There is no code path that substitutes the `freight` DSN when the billing DSN is missing. The process fails to start. That behavior is B1-018 and is not implemented here.

The credential is a Controller-supplied secret outside this repository. This plan writes no secret and does not change `DATABASE_URL`, staging, or production. Rotation is a new secret, a restart of the billing pool, then removal of the old password.

Future rollout, after a separate GO: apply the unnumbered B1 migration, run B1-001..B1-020 on that database, then switch the billing DSN. The protected flag stays off. Rollback order: point the DSN back by a Controller secret change, then run the migration DOWN. DOWN revokes the grants and drops `billing_runtime` only when nothing else depends on it. DOWN does not drop billing, document, or transport tables. UP, DOWN, then UP again is B1-020 and is a future test, not a run in this change.

Local proof uses a disposable test database and the same unnumbered migration. It does not use a shared staging database.

## Tests that belong to each stage

A2G2-001..045 stay specified and not executed. B1-001..B1-020 are the same kind of specification.

| Stage | Tests |
| --- | --- |
| A2G2-0.1B1 Dedicated Billing Login and Legacy Privileges | B1-001..B1-020. A2G2-022, A2G2-024, A2G2-025, A2G2-027, A2G2-028, A2G2-029, A2G2-032, A2G2-039, A2G2-040, A2G2-045 |
| A2G2-0.1B2 Shared Writer Lock Contract and SQL Authority | A2G2-001..A2G2-015, A2G2-021, A2G2-023, A2G2-031, A2G2-033, A2G2-035..A2G2-038, A2G2-041..A2G2-043 |
| A2G2-0.1B3 Five-Path Transactional Billing Integration | A2G2-016..A2G2-020, A2G2-026, A2G2-030, A2G2-034, A2G2-044 |
| A2G2-0.1C Full PostgreSQL Security and Concurrency Acceptance | A2G2-001..045 and B1-001..B1-020, executed only in that stage |

There is no A2G2-0.1B4.

## Dependencies

PR #429 is merged. Merge commit `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae` is `origin/main` at the time this plan was written. Its commits are ancestors of that main. The diff from `69e704a10073eca7e32750e3d4598257a45f95ab` to that main contains no file under `infrastructure/migrations` and does not change `standSchemaVersion`. It does not block the login technically: it changes document-service mutation policy, which B1 does not edit. Controller ordering was PR #429 first, and that merge has happened. R4 merged that main into this branch. The merged ownership contract locks the live document row `FOR UPDATE` and repeats tenant, owner company, and status before a protected mutation. That lock conflicts with the billing reader `FOR SHARE` and does not change it. Evidence immutability is unchanged because PR #429 adds no migration. `CANCELLED`, `ARCHIVED`, and `REJECTED` remain financial revocations. `READY_FOR_SIGNING` remains on the billing allowlist. Document-service runtime activation stays a separate decision, and the billing protected flag stays off. Internal service tokens stay distinct, with no fallback credential.

PR #430 is merged as `329a617ee2531c7312835ca2ed2d19efeee6ae14`. Accepted head `ef313be2e4bd0054a453c2cd0d6466b3d37637b0` is an ancestor of that main. The change is the control-tower test database URL. It does not change billing SQL, roles, or grants, and it does not block B1 technically. R5 merged that main into this branch.

Agent A still owns gateway GRANT-018 and any later infrastructure coordination for the secret and the pool. B1 does not implement GRANT-018.

Agent B's document ownership and mutation contract is the merged PR #429 document. B1 does not change document writes.

Agent C owns the future database-enforced decision writer lock. B1 does not implement that runtime scope.

## B1 acceptance specifications

None of these are executed.

| ID | Specification |
| --- | --- |
| B1-001 | The billing session's `current_user` is the dedicated login |
| B1-002 | That login is not a superuser |
| B1-003 | That login does not have `BYPASSRLS` |
| B1-004 | `SET ROLE freight` fails |
| B1-005 | `SET ROLE` to the migration owner fails |
| B1-006 | `has_table_privilege` is false for direct `SELECT` on the protected evidence, intent, execution, revision, action, and decision tables |
| B1-007 | `has_table_privilege` is false for `UPDATE`, `INSERT`, and `DELETE` on `documents.documents` and the evidence tables |
| B1-008 | `has_table_privilege` is false for `UPDATE`, `INSERT`, and `DELETE` on the transport authority tables named above |
| B1-009 | Function privilege on `transport.pod_completed_delivery_evidence_exists` is false |
| B1-010 | Flag-off settlement create, accessorial, and dispute statements still succeed for an authorized actor |
| B1-011 | Flag-off register create, add item, include, and close still succeed for an authorized actor |
| B1-012 | The payment-obligation lookup used by sync-paid still succeeds, and the login cannot insert or update `billing.payment_obligations` |
| B1-013 | Settlement and register audit inserts still succeed |
| B1-014 | A connection returned to the pool is still the dedicated login |
| B1-015 | `1234.56` at 20 percent remains `246.91` VAT and `1481.47` gross. Null VAT remains zero. Item base `1.255` remains `1.25` |
| B1-016 | The same figures through `CalculateItemAmounts` stay unchanged |
| B1-017 | The protected billing flow stays disabled. `ProductionGate(false)` does not call a definer |
| B1-018 | A missing dedicated credential does not fall back to the `freight` login |
| B1-019 | DOWN revokes the grants and drops the login without dropping business tables |
| B1-020 | UP, DOWN, and UP again leave the same privileges and the same schema version |

## Publication gate

R3 prepared this plan while the unpublished local head followed `4e56aa55334ae5b79cf00e95b94a5d911d0fcd0f` and `origin/main` had moved to `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae`. R3 did not push. R4 merges that main before publication. The privilege flags above stay unapproved.
