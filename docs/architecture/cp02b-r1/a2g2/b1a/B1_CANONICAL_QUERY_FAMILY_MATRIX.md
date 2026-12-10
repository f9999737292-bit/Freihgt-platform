# B1A canonical query family matrix

Source tree: `add9272dddc1b48115b5cc2341f6f0855b4c5bfb` (`origin/main`, merge of PR #431).

Line numbers below are from that tree. The inventory is production Go under `services/billing-register-service/internal/repository`. Files matching `*_test.go` are excluded. `SimulateAuditFailureForTest` and `SimulateRegisterAuditFailureForTest` are test hooks and are not families.

This document freezes the inventory. It does not grant privileges, change SQL, or create a role.

## Count

| Counter | Value |
| --- | --- |
| `QUERY_FAMILIES_TOTAL` | 29 |
| `CROSS_SCHEMA_FAMILIES` | 11 (`Q-XS-01` .. `Q-XS-11`) |
| `BILLING_OWNED_FAMILIES` | 18 (`Q-B-01` .. `Q-B-18`) |

29 is the number of authority families. It is not the number of SQL string literals, tables, or Go methods.

## Grouping methodology

A family is one authority subject: one target relation, or one fixed join that exists only to resolve that subject; one operation class; and one privilege decision.

Two statements belong to the same family when they name the same relation, need the same privilege, and share the same authorization posture. A different `WHERE` clause is recorded inside the family. It does not allocate another identifier.

Rules applied to this inventory:

1. Cross-schema means the target relation is outside schema `billing`. Billing-owned means the target relation is in schema `billing`.
2. A `tenant_id` predicate in application SQL does not change that classification and is not database-level isolation.
3. `Q-B-12` .. `Q-B-16` each contain the tenant-scoped ensure/find statements and the `register_id`-only list. The list is a member of that family, not a new family.
4. Every unscoped `SUM` of `billing.billing_register_items` is a member of `Q-B-10`.
5. Insert, claim, lock, publish, retry, fail, and gauge statements on `billing.freight_cost_outbox` are one family, `Q-B-18`, because they are one lifecycle. The privilege split between API and worker is specified in `B1_OUTBOX_WORKER_AUTHORITY.md`. It does not split the family id.
6. Sibling reads of `billing.freight_settlements` that use `tenant_id` stay in `Q-B-01`. The register read that omits `tenant_id` is `Q-B-08` because that omission is its own privilege and remediation decision.

## Facts shared by every family

**Existing privileges.** Every statement runs on the billing-register-service pool. Migration `000103` states that login `freight` remains the shared login until a later role split and can bypass grants. No `billing_runtime` role exists in this tree. There is no dedicated billing grant to cite.

**RLS status.** Row level security in this tree is enabled on `documents.write_grant_spent` (`000106`) and `documents.document_create_idempotency` (`000107`). None of the 29 families read those tables. RLS on every target relation below is **absent**.

**Execution context.** `cmd/server/main.go` opens one pool from `cfg.DatabaseURL`. HTTP handlers and, when `cfg.Outbox.Enabled` is true, `outbox.Worker` use that pool. The worker mix is specific to `Q-B-18`. All other families run on the request path or inside the request transaction that also inserts outbox rows.

**Caller identity.** `resolveVerifiedTenant` reads header `X-Tenant-ID`. `resolveVerifiedUser` reads `X-User-ID`. `resolveTrustedCompanyContext` reads `X-Company-ID` and `X-Actor-Kind` (`internal/http/handlers/identity.go`, `actor_resolver.go`). `ResolveTrustedSettlementActor` compares those values with membership rows loaded by the header tenant. A header value copied into SQL is an application input. It is not a database authority context.

**Required authority and minimum privilege** in the cross-schema rows are proposals. `CROSS_SCHEMA_GRANTS_APPROVED=NO`. `TABLE_WIDE_GRANTS_APPROVED=NO`. Direct column `SELECT` is not approved. No statement in this document has been executed as a grant.

---

## Q-XS-01 Shipment context

| Field | Value |
| --- | --- |
| Source | `freight_settlement_repository.go` `LoadShipmentContext` lines 65–80 |
| SQL | `SELECT s.id, s.transport_order_id, s.status, s.carrier_company_id FROM transport.shipments s WHERE s.id = $1 AND s.tenant_id = $2 AND s.deleted_at IS NULL` |
| Target | `transport.shipments` |
| Required columns | Returned: `id`, `transport_order_id`, `status`, `carrier_company_id`. Predicate: `tenant_id`, `deleted_at` |
| Operation | `SELECT` |
| Tenant predicate | `s.tenant_id = $2`. `$2` is the method `tenantID`, supplied from the actor header on the settlement path |
| Company predicate | None in SQL. Go later compares the shipment carrier with the carrier taken from the snapshot or award |
| Parent authorization | None. This read is the start of shipment context |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request pool, before settlement insert |
| Reachability | HTTP settlement create calls `LoadShipmentContext`. The protected billing path must not use this read as financial authority (Decision 004, already frozen) |
| Required authority | The shipment row's own `tenant_id` and `carrier_company_id`. The caller's tenant argument is a candidate selector |
| Minimum proposed privilege | `EXECUTE` on `transport.billing_shipment_context(uuid, uuid, uuid)` only. No `SELECT` on `transport.shipments` |
| Required remediation | Replace the direct read with the restricted function in `B1_CROSS_SCHEMA_AUTHORITY_CONTRACT.md`. Keep flag-off settlement behavior |
| Acceptance | `B1-021`, `B1-033`, `B1-034` |

## Q-XS-02 Order pricing version

| Field | Value |
| --- | --- |
| Source | `LoadShipmentContext` lines 82–85 |
| SQL | `SELECT pricing_model_version FROM transport.transport_orders WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL` |
| Target | `transport.transport_orders` |
| Required columns | Returned: `pricing_model_version`. Predicate: `id`, `tenant_id`, `deleted_at` |
| Operation | `SELECT` |
| Tenant predicate | `tenant_id = $2` with the same caller tenant as Q-XS-01 |
| Company predicate | None |
| Parent authorization | Runs only after Q-XS-01 returns a `transport_order_id` |
| Existing privileges | Shared login `freight`. `shipment_runtime` already has table `SELECT` and a narrow `UPDATE` on this table (`000105`). That grant is not a billing grant |
| RLS | Absent |
| Execution context | Same request as Q-XS-01 |
| Reachability | HTTP settlement create, inside `LoadShipmentContext` |
| Required authority | The order row identified by the shipment's `transport_order_id`. Returned version chooses snapshot versus award. Caller tenant must match the order row's `tenant_id` |
| Minimum proposed privilege | `EXECUTE` on `transport.billing_order_pricing_version(uuid, uuid)` only. No `SELECT` or `UPDATE` on `transport.transport_orders` |
| Required remediation | Restricted function. The billing login receives no shipment-runtime grant and no `UPDATE` |
| Acceptance | `B1-008`, `B1-033`, `B1-034` |

## Q-XS-03 Rate snapshot

| Field | Value |
| --- | --- |
| Source | `LoadShipmentContext` lines 96–99, executed when `pricing_model_version = SNAPSHOT_V1` |
| SQL | `SELECT id, buyer_company_id, carrier_company_id, total_amount::text, currency_code, pricing_source, award_link_id FROM transport.transport_order_rate_snapshots WHERE transport_order_id = $1 AND tenant_id = $2` |
| Target | `transport.transport_order_rate_snapshots` |
| Required columns | `id`, `buyer_company_id`, `carrier_company_id`, `total_amount`, `currency_code`, `pricing_source`, `award_link_id`, `transport_order_id`, `tenant_id` |
| Operation | `SELECT` |
| Tenant predicate | `tenant_id = $2` (caller tenant). No `deleted_at` predicate in this statement |
| Company predicate | None in SQL. The returned buyer and carrier become the settlement parties |
| Parent authorization | Q-XS-02 returned `SNAPSHOT_V1` |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Same request as Q-XS-01 |
| Reachability | HTTP settlement create on the snapshot pricing branch |
| Required authority | The snapshot row for the server-loaded order. `total_amount` is commercial data. A caller-supplied tenant is not authority to read another tenant's snapshot |
| Minimum proposed privilege | `EXECUTE` on `transport.billing_rate_snapshot(uuid, uuid)` only. No table `SELECT` |
| Required remediation | Restricted function returns the named columns only when the snapshot's `tenant_id` equals the order's `tenant_id` and the candidate tenant |
| Acceptance | `B1-022`, `B1-033`, `B1-015` |

## Q-XS-04 RFx award fallback

| Field | Value |
| --- | --- |
| Source | `LoadShipmentContext` lines 124–127, executed when the order is not `SNAPSHOT_V1` |
| SQL | `SELECT id, buyer_company_id, carrier_company_id, amount::text, currency_code, NULL::float8 FROM rfx.rfx_award_transport_orders WHERE tenant_id = $1 AND transport_order_id = $2` |
| Target | `rfx.rfx_award_transport_orders` |
| Required columns | `id`, `buyer_company_id`, `carrier_company_id`, `amount`, `currency_code`, `tenant_id`, `transport_order_id` |
| Operation | `SELECT` |
| Tenant predicate | `tenant_id = $1` (caller tenant) |
| Company predicate | None in SQL |
| Parent authorization | Q-XS-02 returned a version other than `SNAPSHOT_V1`, including NULL |
| Existing privileges | Shared login `freight`. `000105` grants `shipment_runtime` table `SELECT` and revokes its `INSERT`/`UPDATE`/`DELETE`. That is not a billing grant |
| RLS | Absent |
| Execution context | Same request as Q-XS-01 |
| Reachability | HTTP settlement create on the legacy pricing branch. The method increments `IncLegacyPricingFallback` |
| Required authority | The award row for the server-loaded order. Amount and buyer/carrier are commercial authority for the non-snapshot path |
| Minimum proposed privilege | `EXECUTE` on `rfx.billing_award_fallback(uuid, uuid)` only. No table `SELECT` |
| Required remediation | Restricted function. Billing login is not a member of `shipment_runtime` |
| Acceptance | `B1-022`, `B1-033`, `B1-034` |

## Q-XS-05 Legacy POD existence

| Field | Value |
| --- | --- |
| Source | `LoadShipmentContext` lines 155–161 |
| SQL | `SELECT EXISTS (SELECT 1 FROM documents.documents d WHERE d.tenant_id = $1 AND d.related_entity_type = 'SHIPMENT' AND d.related_entity_id = $2 AND d.document_type = 'POD' AND d.deleted_at IS NULL)` |
| Target | `documents.documents` |
| Required columns | `tenant_id`, `related_entity_type`, `related_entity_id`, `document_type`, `deleted_at`. No payload, owner, or status column is read |
| Operation | `SELECT` existence |
| Tenant predicate | `d.tenant_id = $1` (caller tenant) |
| Company predicate | None |
| Parent authorization | Shipment id from Q-XS-01 |
| Existing privileges | Shared login `freight`. `000105` grants `shipment_runtime` table `SELECT` on `documents.documents` |
| RLS | Absent on `documents.documents` |
| Execution context | Same request. The boolean is `HasPOD` and feeds `SettlementDocumentaryProof` before the audit transaction |
| Reachability | HTTP settlement create. This predicate ignores document status (`J-A2G2-LOW-002`). It must not satisfy mandatory protected evidence |
| Required authority | Existence of a non-deleted POD document linked to the shipment. Status is intentionally unread on this legacy path |
| Minimum proposed privilege | `EXECUTE` on `documents.billing_legacy_pod_exists(uuid, uuid)` only. No `SELECT` on `documents.documents`. No `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` |
| Required remediation | Restricted existence function. Protected evidence stays a later B2 function, not this one |
| Acceptance | `B1-006`, `B1-009`, `B1-017`, `B1-034` |

## Q-XS-06 Document link check

| Field | Value |
| --- | --- |
| Source | `validateEvidenceDocument` lines 671–677, called from `ProposeAccessorial` when `EvidenceDocumentID` is set |
| SQL | `SELECT EXISTS (SELECT 1 FROM documents.documents WHERE id = $1 AND tenant_id = $2 AND related_entity_type = 'SHIPMENT' AND related_entity_id = $3 AND deleted_at IS NULL)` |
| Target | `documents.documents` |
| Required columns | `id`, `tenant_id`, `related_entity_type`, `related_entity_id`, `deleted_at` |
| Operation | `SELECT` existence |
| Tenant predicate | `tenant_id = $2` (caller tenant) |
| Company predicate | None. No `owner_company_id` check |
| Parent authorization | Settlement already loaded by `GetByIDAndTenant` for the same tenant. Shipment id comes from that settlement row |
| Existing privileges | Shared login `freight` |
| RLS | Absent on `documents.documents` |
| Execution context | Request pool, accessorial propose |
| Reachability | HTTP accessorial propose when an evidence document id is present |
| Required authority | The document row is linked to the settlement's shipment and the document's stored tenant. A document id alone is not authority |
| Minimum proposed privilege | `EXECUTE` on `documents.billing_shipment_document_link(uuid, uuid, uuid)` only. No table `SELECT`, `UPDATE`, `INSERT`, or `DELETE` |
| Required remediation | Restricted existence function. The billing login cannot read document bodies or change document status |
| Acceptance | `B1-007`, `B1-023`, `B1-033` |

## Q-XS-07 Shipment status

| Field | Value |
| --- | --- |
| Source | `BillingRegisterRepository.GetShipmentStatus` lines 50–51 |
| SQL | `SELECT status FROM transport.shipments WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL` |
| Target | `transport.shipments` |
| Required columns | Returned: `status`. Predicate: `id`, `tenant_id`, `deleted_at` |
| Operation | `SELECT` |
| Tenant predicate | `tenant_id = $2` (caller tenant) |
| Company predicate | None |
| Parent authorization | None in this statement. Callers use it as an eligibility check for register items |
| Existing privileges | Shared login `freight`. `000104` grants `shipment_runtime` table `SELECT, UPDATE` on `transport.shipments` |
| RLS | Absent |
| Execution context | Request pool |
| Reachability | Register item and inclusion paths in billing-register-service. Billing does not update shipment status |
| Required authority | Status of the shipment row. The billing login must not update `transport.shipments` |
| Minimum proposed privilege | `EXECUTE` on `transport.billing_shipment_status(uuid, uuid)` only |
| Required remediation | Restricted function. No `UPDATE` on `transport.shipments` for the billing login |
| Acceptance | `B1-008`, `B1-021`, `B1-034` |

## Q-XS-08 Company membership

| Field | Value |
| --- | --- |
| Source | `MembershipRepository.ListUserCompanyMemberships` lines 21–31 |
| SQL | `SELECT c.id, c.company_type, COALESCE(array_agg(DISTINCT ro.code) FILTER (WHERE ro.code IS NOT NULL), '{}') FROM core.company_memberships m JOIN core.companies c ON c.id = m.company_id AND c.tenant_id = m.tenant_id LEFT JOIN core.user_roles ur ON ur.user_id = m.user_id AND ur.company_id = m.company_id AND ur.tenant_id = m.tenant_id LEFT JOIN core.roles ro ON ro.id = ur.role_id AND ro.deleted_at IS NULL WHERE m.tenant_id = $1 AND m.user_id = $2 AND m.deleted_at IS NULL AND m.status = 'ACTIVE' AND c.deleted_at IS NULL AND c.status = 'ACTIVE' GROUP BY c.id, c.company_type ORDER BY c.legal_name ASC` |
| Target | `core.company_memberships`, `core.companies`, `core.user_roles`, `core.roles` |
| Required columns | Returned: `companies.id`, `companies.company_type`, `roles.code`. Internal to the function: `companies.legal_name` (sort only), `companies.tenant_id`, `companies.deleted_at`, `companies.status`, membership `tenant_id`, `user_id`, `company_id`, `deleted_at`, `status`, `user_roles.user_id`, `user_roles.company_id`, `user_roles.tenant_id`, `user_roles.role_id`, `roles.id`, `roles.deleted_at` |
| Operation | `SELECT` |
| Tenant predicate | `m.tenant_id = $1` and the joins repeat tenant equality. `$1` is the header tenant |
| Company predicate | None in the filter. The result is the user's active companies. The service then matches `X-Company-ID` in Go |
| Parent authorization | None. This query is the membership source for actor resolution |
| Existing privileges | Shared login `freight`. `shipment_runtime` has table `SELECT` on `core.company_memberships`, `core.user_roles`, `core.roles` (`000105`) and on `core.companies` (`000104`) |
| RLS | Absent |
| Execution context | `SettlementActorResolver.FromRequest`, before the handler calls the service |
| Reachability | Every billing HTTP handler that calls `FromRequest` |
| Required authority | Active membership rows for one user inside one tenant. The user id and tenant id arguments are not self-authenticating |
| Minimum proposed privilege | `EXECUTE` on `core.billing_user_company_memberships(uuid, uuid)` only. No table `SELECT` on the four core tables |
| Required remediation | Restricted function. `legal_name` stays inside the function and is not returned |
| Acceptance | `B1-024`, `B1-033` |

## Q-XS-09 Global role codes

| Field | Value |
| --- | --- |
| Source | `ListUserGlobalRoleCodes` lines 51–57 |
| SQL | `SELECT DISTINCT ro.code FROM core.user_roles ur JOIN core.roles ro ON ro.id = ur.role_id AND ro.deleted_at IS NULL WHERE ur.tenant_id = $1 AND ur.user_id = $2 ORDER BY ro.code ASC` |
| Target | `core.user_roles`, `core.roles` |
| Required columns | Returned: `roles.code`. Predicate: `user_roles.tenant_id`, `user_roles.user_id`, `user_roles.role_id`, `roles.id`, `roles.deleted_at` |
| Operation | `SELECT` |
| Tenant predicate | `ur.tenant_id = $1` (header tenant) |
| Company predicate | None. A company filter would drop roles that are not company-scoped, including the `PLATFORM_ADMIN` check |
| Parent authorization | Same request as Q-XS-08. `HasPlatformAdminRole` reads the result. Platform admin still requires a validated membership (`ResolveTrustedSettlementActor`) |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | `FromRequest` |
| Reachability | Same HTTP handlers as Q-XS-08 |
| Required authority | Role codes stored for that user and tenant. The function must not become a directory of every user |
| Minimum proposed privilege | `EXECUTE` on `core.billing_user_role_codes(uuid, uuid)` only |
| Required remediation | Restricted function. No membership in `company_runtime` |
| Acceptance | `B1-024`, `B1-030` |

## Q-XS-10 Active company in tenant

| Field | Value |
| --- | --- |
| Source | `CompanyExistsInTenant` lines 75–80 |
| SQL | `SELECT EXISTS (SELECT 1 FROM core.companies WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL AND status = 'ACTIVE')` |
| Target | `core.companies` |
| Required columns | `id`, `tenant_id`, `deleted_at`, `status` |
| Operation | `SELECT` existence |
| Tenant predicate | `tenant_id = $2` |
| Company predicate | `id = $1` |
| Parent authorization | Caller already chose the company id |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Membership repository. Present on the repository used by actor resolution |
| Reachability | Repository method. The HTTP actor path uses Q-XS-08 and Q-XS-09. This method remains part of the billing repository surface |
| Required authority | The company row is active and its stored `tenant_id` equals the candidate tenant |
| Minimum proposed privilege | `EXECUTE` on `core.billing_company_active(uuid, uuid)` only |
| Required remediation | Restricted existence function. Keep the `status = 'ACTIVE'` predicate; do not collapse this family into Q-XS-11 |
| Acceptance | `B1-024` |

## Q-XS-11 Company identity for registers

| Field | Value |
| --- | --- |
| Source | `BillingRegisterRepository.CompanyExists` lines 41–42 |
| SQL | `SELECT EXISTS (SELECT 1 FROM core.companies WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL)` |
| Target | `core.companies` |
| Required columns | `id`, `tenant_id`, `deleted_at`. `status` is not read |
| Operation | `SELECT` existence |
| Tenant predicate | `tenant_id = $2` (actor tenant in `BillingRegisterService.CreateForActor`) |
| Company predicate | `id = $1`. The service calls this for customer and contractor company ids |
| Parent authorization | None. This is the company check before register insert |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Register create request |
| Reachability | HTTP register create via `CompanyExists` |
| Required authority | A non-deleted company row whose stored tenant equals the candidate tenant. Absence of `status = 'ACTIVE'` is an existing difference from Q-XS-10 and stays visible |
| Minimum proposed privilege | `EXECUTE` on `core.billing_company_exists(uuid, uuid)` only |
| Required remediation | Separate restricted function. Do not widen it to table `SELECT`. A later controller choice may add `status = 'ACTIVE'`; this freeze does not silently change the predicate |
| Acceptance | `B1-024`, `B1-034` |

---

## Q-B-01 Settlement reads

| Field | Value |
| --- | --- |
| Source | `freightSettlementSelectColumns` in `freight_cost_outbox_queries.go` lines 87–92. Readers: `GetByIDAndTenant`, `List`, `findSettlementByIdempotency`, `findSettlementByShipment`, `getByIDTx`, `getSettlementByIDTx`, and the internal reads `GetInternalByTransportOrder`, `BatchGetInternalByTransportOrders`, `GetInternalBillingLink`, `querySettlementSnapshotMoneyTx`, `querySettlementTotalWithoutVATTx` |
| SQL | `SELECT` of `id, tenant_id, shipment_id, transport_order_id, buyer_company_id, carrier_company_id, award_link_id, settlement_number, base_freight_amount, currency_code, vat_rate, approved_accessorial_total, total_without_vat, vat_amount, total_with_vat, status, service_accepted_at, service_accepted_by, billing_register_id, billing_register_item_id, idempotency_key, version, billing_link_revision, created_at, created_by, updated_at, rate_snapshot_id, pricing_source` from `billing.freight_settlements`. Predicates observed: `id AND tenant_id AND deleted_at IS NULL`; `tenant_id AND idempotency_key AND deleted_at IS NULL`; `tenant_id AND shipment_id`; list filter starting at `tenant_id` |
| Target | `billing.freight_settlements` |
| Required columns | The select list above, plus `deleted_at` in predicates |
| Operation | `SELECT` |
| Tenant predicate | Present on the statements named above |
| Company predicate | Not in the list SQL. `FreightSettlementService.GetDetail` calls `ValidateSettlementAccess` with the actor company after the tenant-scoped read. List filters can add buyer or carrier company |
| Parent authorization | Settlement id is the parent for accessorial and dispute reads |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request pool and request transactions |
| Reachability | HTTP settlement get, list, and the write paths that re-read the row |
| Required authority | Row `tenant_id` plus the service company check for actor-facing reads |
| Minimum proposed privilege | `SELECT` on the columns listed, for `billing_runtime` only |
| Required remediation | Keep the tenant predicates. Do not grant this `SELECT` to the outbox worker |
| Acceptance | `B1-010`, `B1-029`, `B1-034` |

## Q-B-02 Settlement insert

| Field | Value |
| --- | --- |
| Source | `CreateSettlement` lines 218–225 |
| SQL | `INSERT INTO billing.freight_settlements (tenant_id, shipment_id, transport_order_id, buyer_company_id, carrier_company_id, award_link_id, settlement_number, base_freight_amount, currency_code, vat_rate, approved_accessorial_total, total_without_vat, vat_amount, total_with_vat, status, idempotency_key, created_by, rate_snapshot_id, pricing_source) VALUES (...) RETURNING` the Q-B-01 column list |
| Target | `billing.freight_settlements` |
| Required columns | Insert columns above. `id` is omitted and defaults to `gen_random_uuid()`. `RETURNING` needs the Q-B-01 select columns |
| Operation | `INSERT` plus `SELECT` for `RETURNING` |
| Tenant predicate | `tenant_id` is written from `in.TenantID` |
| Company predicate | Buyer and carrier are copied from shipment context after `ValidateSettlementAccess` |
| Parent authorization | Q-XS-01..04 context for the same request |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | `withAuditTx` on the request pool |
| Reachability | HTTP settlement create |
| Required authority | Parties and amount come from the shipment context, not from client-supplied money fields |
| Minimum proposed privilege | `INSERT` on the listed columns and `SELECT` on the returning columns, for `billing_runtime` |
| Required remediation | No column expansion. Idempotency remains the existing partial unique index on `(tenant_id, idempotency_key)` |
| Acceptance | `B1-010`, `B1-015`, `B1-034` |

## Q-B-03 Settlement update

| Field | Value |
| --- | --- |
| Source | `updateSettlementStatus`; `TransitionStatus` accept update lines 563–565; `IncludeInRegister` lines 625–628; `recalculateSettlementTotals` lines 710–712; link updates in `billing_settlement_link_repository.go` `linkSettlementToRegisterTx` and `RemoveSettlement` |
| SQL | `UPDATE billing.freight_settlements` setting, across those statements: `status`, `service_accepted_at`, `service_accepted_by`, `updated_at`, `version`, `billing_register_id`, `billing_register_item_id`, `billing_link_revision`, `approved_accessorial_total`, `total_without_vat`, `vat_amount`, `total_with_vat`. Predicates include `id`, `tenant_id`, and `deleted_at IS NULL` |
| Target | `billing.freight_settlements` |
| Required columns | The `SET` columns above. `version` is incremented, not client-authored |
| Operation | `UPDATE` |
| Tenant predicate | Present on the reviewed statements |
| Company predicate | Enforced in Go before the update (`TransitionStatus`, `authorizeIncludeInRegister`, accessorial review) |
| Parent authorization | Settlement row locked in the same transaction by the surrounding method |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request transaction |
| Reachability | HTTP status transition, include, and settlement unlink |
| Required authority | Update only the settlement whose `tenant_id` is the actor tenant |
| Minimum proposed privilege | `UPDATE` on the `SET` columns listed, for `billing_runtime`. No `DELETE` |
| Required remediation | Keep tenant predicates. Worker login receives none of these columns |
| Acceptance | `B1-010`, `B1-015`, `B1-029` |

## Q-B-04 Accessorials

| Field | Value |
| --- | --- |
| Source | `ProposeAccessorial` insert lines 348–354; `ReviewAccessorial` update; `listAccessorials`; `listInternalApprovedAccessorials`; `listInternalAccessorialLinesBySettlements`; sums inside `recalculateSettlementTotals` and internal reads |
| SQL | `INSERT` columns `tenant_id, settlement_id, charge_code, description, amount, currency_code, status, submitted_by, submitted_by_company_id, evidence_document_id, evidence_type`. `UPDATE` sets `status`, `updated_at`. `SELECT` reads `id, tenant_id, settlement_id, charge_code, description, amount, currency_code, status, submitted_by, submitted_by_company_id, evidence_document_id, evidence_type, created_at, updated_at` with `settlement_id` and `tenant_id` |
| Target | `billing.settlement_accessorials` |
| Required columns | Those listed |
| Operation | `SELECT`, `INSERT`, `UPDATE` |
| Tenant predicate | Present on insert, list, review, and the approved-amount sum |
| Company predicate | Propose requires carrier company match in Go. Review requires the actor kind checked by `ReviewAccessorial` |
| Parent authorization | Parent settlement loaded with `GetByIDAndTenant` |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request transaction |
| Reachability | HTTP propose and review accessorial |
| Required authority | Accessorial rows of the parent settlement in the actor tenant |
| Minimum proposed privilege | `SELECT`, `INSERT`, `UPDATE` on the listed columns for `billing_runtime`. No `DELETE` |
| Required remediation | Keep tenant predicates. Evidence document id is checked by Q-XS-06 before insert |
| Acceptance | `B1-010`, `B1-023` |

## Q-B-05 Disputes

| Field | Value |
| --- | --- |
| Source | `RaiseDispute` insert; `ResolveDispute` update; `listDisputes`; `hasOpenDisputes`; `countOpenDisputes`; `countOpenDisputesAt`; `countOpenSettlementDisputesTx` |
| SQL | `INSERT INTO billing.settlement_disputes (tenant_id, settlement_id, accessorial_id, reason, raised_by, raised_by_company_id, status)` returning `id, tenant_id, settlement_id, accessorial_id, reason, raised_by, raised_by_company_id, status, resolution_note, resolved_by, resolved_at, created_at, updated_at`. `UPDATE` sets `status, resolution_note, resolved_by, resolved_at, updated_at` where `id`, `settlement_id`, `tenant_id`, and `status` match. Counts use `settlement_id`, `tenant_id`, and `status` |
| Target | `billing.settlement_disputes` |
| Required columns | Columns named by those statements: identifiers, `tenant_id`, `settlement_id`, `status`, reason and resolution fields the insert writes, `created_at` / `updated_at` where selected |
| Operation | `SELECT`, `INSERT`, `UPDATE` |
| Tenant predicate | Present on the count and list statements reviewed |
| Company predicate | Raise and resolve check actor kind in Go |
| Parent authorization | Parent settlement is tenant-scoped |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request transaction. Open-dispute count also runs inside approval |
| Reachability | HTTP raise and resolve dispute; approval reads the count |
| Required authority | Disputes of the parent settlement in the actor tenant |
| Minimum proposed privilege | `SELECT`, `INSERT`, `UPDATE` for `billing_runtime`. No `DELETE` |
| Required remediation | Keep `tenant_id` on counts. Approval must keep seeing open disputes in the same tenant |
| Acceptance | `B1-010`, `B1-034` |

## Q-B-06 Settlement audit insert

| Field | Value |
| --- | --- |
| Source | `insertAuditEvent` line 897; `insertSettlementAuditEvent` in `billing_settlement_link_repository.go` line 409 |
| SQL | `INSERT INTO billing.settlement_audit_events (tenant_id, settlement_id, event_type, actor_user_id, actor_company_id, payload)` |
| Target | `billing.settlement_audit_events` |
| Required columns | Those six |
| Operation | `INSERT` |
| Tenant predicate | `tenant_id` is written, not used as a read filter |
| Company predicate | `actor_company_id` is stored |
| Parent authorization | Called inside the same transaction as the settlement change |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request transaction |
| Reachability | Settlement and link mutations that emit audit |
| Required authority | Append-only audit for the tenant of the mutation |
| Minimum proposed privilege | `INSERT` on the six columns. No `SELECT`, `UPDATE`, or `DELETE` |
| Required remediation | Do not add a read grant for the login in B1B |
| Acceptance | `B1-013` |

## Q-B-07 Register tenant-scoped reads and writes

| Field | Value |
| --- | --- |
| Source | `Create`, `GetByIDAndTenant`, `List`, `Calculate`, `RecalculateAfterItemChange`, `Approve`, `UpdateStatus`, `lockRegisterByIDTx`, `getRegisterByIDTx`, `GetInternalPayable`, `CreateWithAudit` and the status updates in `billing_register_mutations_repository.go`, `closing_package_repository.go`, `closing_document_repository.go` |
| SQL | `INSERT` columns `tenant_id, register_number, customer_company_id, contractor_company_id, contract_id, period_from, period_to, currency_code, vat_rate, status`. `SELECT` / `RETURNING` columns `id, tenant_id, register_number, customer_company_id, contractor_company_id, contract_id, period_from, period_to, currency_code, vat_rate, status, total_without_vat, vat_amount, total_with_vat, created_at, approved_at, approved_by, updated_at, version`. `UPDATE` sets `total_without_vat`, `vat_amount`, `total_with_vat`, `status`, `version`, `updated_at`, `approved_at`, `approved_by`. `List` starts `WHERE tenant_id = $1 AND deleted_at IS NULL` and may add `customer_company_id` or `contractor_company_id`. Conflict path updates `updated_at` on `(tenant_id, register_number)` |
| Target | `billing.billing_registers` |
| Required columns | Those listed, plus `deleted_at` in predicates |
| Operation | `SELECT`, `INSERT`, `UPDATE` |
| Tenant predicate | Present on `GetByIDAndTenant`, `List`, and the reviewed updates |
| Company predicate | `List` adds the actor company in `BillingRegisterService.List` (buyer forces `customer_company_id`, carrier forces `contractor_company_id`). `GetByID` on the service calls `ValidateBillingRegisterAccess` after `GetDetailByTenant` |
| Parent authorization | Register id plus tenant is the parent for items and closing documents |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request pool and request transactions |
| Reachability | HTTP register create, list, get, calculate, approve, status, close |
| Required authority | Register row in the actor tenant, then the actor company |
| Minimum proposed privilege | `SELECT`, `INSERT`, and `UPDATE` on the listed columns for `billing_runtime`. No `DELETE` |
| Required remediation | This family is the tenant-scoped register path. The unscoped read stays `Q-B-08` and is not folded in |
| Acceptance | `B1-011`, `B1-025`, `B1-034` |

## Q-B-08 Register read without tenant

| Field | Value |
| --- | --- |
| Source | `BillingRegisterRepository.GetByID` lines 105–122. `GetDetail` line 173 calls it |
| SQL | `SELECT id, tenant_id, register_number, customer_company_id, contractor_company_id, contract_id, period_from, period_to, currency_code, vat_rate, status, total_without_vat, vat_amount, total_with_vat, created_at, approved_at, approved_by, updated_at, version FROM billing.billing_registers WHERE id = $1 AND deleted_at IS NULL` |
| Target | `billing.billing_registers` |
| Required columns | Same select list as Q-B-07 |
| Operation | `SELECT` |
| Tenant predicate | Absent |
| Company predicate | Absent |
| Parent authorization | None. The row's `tenant_id` is discovered from the id |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Repository method on the shared pool |
| Reachability | `GetDetail` is on the repository and on the service store interface. Production service methods call `GetDetailByTenant` (`billing_register_service.go` lines 120 and 366). No production caller of repository `GetDetail` was found. HTTP get uses `GetDetailByTenant` plus `ValidateBillingRegisterAccess`. A confirmed public IDOR is not declared |
| Required authority | The same tenant-scoped parent as Q-B-07 |
| Minimum proposed privilege | No separate grant. After remediation the only read is the Q-B-07 column `SELECT` |
| Required remediation | Specified in `B1_BILLING_REPOSITORY_PREDICATE_CONTRACT.md`. Finding `J-A2G2-B1-LOW-001` |
| Acceptance | `B1-025` |

## Q-B-09 Register items

| Field | Value |
| --- | --- |
| Source | `ListItems`; `AddItem` inserts in `billing_register_repository.go` lines 273 and 314; `includeSettlementInRegisterTx` insert line 805; `IncludeSettlement` insert line 99; `findRegisterItemBySettlementTx`; `findRegisterItemBySettlementAnyTx`; `registerShipmentIDsForUpdate`; delete in `RemoveSettlement` line 168; lookup `existingItem` in `freight_settlement_repository.go` line 794 |
| SQL | `INSERT` columns cover `tenant_id, register_id, settlement_id, shipment_id, transport_order_id, carrier_company_id, route_description, pickup_date, delivery_date, shipper_company_id, consignee_company_id, base_amount, extra_charges, penalties, amount_without_vat, vat_rate, vat_amount, amount_with_vat, status, created_by` (each statement writes a subset). `ListItems` filters `register_id AND tenant_id`. `DELETE FROM billing.billing_register_items WHERE id AND register_id AND tenant_id`. `existingItem` is `SELECT id FROM billing.billing_register_items WHERE register_id = $1 AND shipment_id = $2` with no tenant predicate |
| Target | `billing.billing_register_items` |
| Required columns | The insert and returning columns above, plus `id` and `deleted_at` where the statements name them |
| Operation | `SELECT`, `INSERT`, `UPDATE`, `DELETE` |
| Tenant predicate | Present on `ListItems` and the delete. Absent on `existingItem` |
| Company predicate | Parent register access is checked in the service before item mutation |
| Parent authorization | Register id. `ListItems` also receives `tenantID` |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request transaction |
| Reachability | HTTP add item, include, and remove. `existingItem` runs inside include-in-register |
| Required authority | Items whose `tenant_id` equals the parent register tenant |
| Minimum proposed privilege | `SELECT`, `INSERT`, `UPDATE`, `DELETE` on the item columns the statements use, for `billing_runtime` |
| Required remediation | Add `tenant_id` to `existingItem`. Keep tenant on list and delete. Child reads must not outlive a failed parent check |
| Acceptance | `B1-011`, `B1-026` |

## Q-B-10 Register item sums without tenant

| Field | Value |
| --- | --- |
| Source | `sumItemTotals` lines 499–502; `sumItemTotalsTx` in `billing_register_mutations_repository.go` lines 229–232; the three scalar subqueries in `freight_settlement_repository.go` lines 822–828; the three scalar subqueries in `recalculateRegisterTotalsTx` lines 361–367 |
| SQL | `SELECT COALESCE(SUM(amount_without_vat),0), COALESCE(SUM(vat_amount),0), COALESCE(SUM(amount_with_vat),0) FROM billing.billing_register_items WHERE register_id = $1` and the same three sums as separate subqueries. The outer `UPDATE` of `billing.billing_registers` in those flows includes `tenant_id`. The inner sums do not |
| Target | `billing.billing_register_items` |
| Required columns | `amount_without_vat`, `vat_amount`, `amount_with_vat`, `register_id`, and after remediation `tenant_id` |
| Operation | `SELECT` aggregate |
| Tenant predicate | Absent |
| Company predicate | Absent |
| Parent authorization | Caller holds a register id. Several callers already loaded that register with a tenant predicate |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Calculate, item change, include, and link transactions |
| Reachability | HTTP calculate and the include/link paths. The SQL itself accepts any `register_id` |
| Required authority | Sum only items of the parent register in the parent tenant |
| Minimum proposed privilege | Covered by the Q-B-09 `SELECT`. No extra grant |
| Required remediation | Pass `tenantID` into every sum and add `AND tenant_id = $2` |
| Acceptance | `B1-026`, `B1-015` |

## Q-B-11 Register audit insert

| Field | Value |
| --- | --- |
| Source | `insertRegisterAuditEvent` line 397 |
| SQL | `INSERT INTO billing.billing_register_audit_events (tenant_id, register_id, event_type, actor_user_id, actor_company_id, payload)` |
| Target | `billing.billing_register_audit_events` |
| Required columns | Those six |
| Operation | `INSERT` |
| Tenant predicate | Value is written |
| Company predicate | `actor_company_id` is stored |
| Parent authorization | Same transaction as the register change |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request transaction |
| Reachability | Register mutations that call the helper, including payment sync |
| Required authority | Append-only audit for the register tenant |
| Minimum proposed privilege | `INSERT` on the six columns. No `SELECT`, `UPDATE`, or `DELETE` |
| Required remediation | No read grant in B1B |
| Acceptance | `B1-013` |

## Q-B-12 Closing packages

| Field | Value |
| --- | --- |
| Source | Tenant-scoped: `createPackageWithDocuments` insert lines 80–83 and `findPackageByRegisterTx` line 176. Unscoped list: `listPackages` lines 511–514 |
| SQL | `INSERT INTO billing.closing_document_packages (tenant_id, register_id, package_number, package_type, status) ... RETURNING id, tenant_id, register_id, package_number, package_type, status, created_at`. Find: `WHERE register_id = $1 AND tenant_id = $2`. List: `SELECT id, tenant_id, register_id, package_number, package_type, status, created_at FROM billing.closing_document_packages WHERE register_id = $1 ORDER BY created_at ASC` |
| Target | `billing.closing_document_packages` |
| Required columns | Those listed |
| Operation | `SELECT`, `INSERT` |
| Tenant predicate | Present on insert and find. Absent on `listPackages` |
| Company predicate | Parent register company check on the HTTP detail and create paths |
| Parent authorization | `GetDetailByTenant` loads the parent with tenant, then calls `listPackages(ctx, id)` without passing tenant |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Request pool. The list runs on the HTTP detail path |
| Reachability | HTTP package create uses the tenant-scoped find. HTTP register detail uses the unscoped list after the parent check. `GetDetail` would use the same list with no parent tenant check and has no production caller found |
| Required authority | Packages whose `tenant_id` equals the parent register tenant |
| Minimum proposed privilege | `SELECT` and `INSERT` on the listed columns for `billing_runtime`. No `UPDATE` or `DELETE` |
| Required remediation | `listPackages(ctx, registerID, tenantID)` with `AND tenant_id = $2` |
| Acceptance | `B1-026`, `B1-034` |

## Q-B-13 Invoices

| Field | Value |
| --- | --- |
| Source | `ensureInvoiceTx` / `findInvoiceByRegisterTx` in `closing_document_idempotent.go`. List: `listInvoices` lines 523–527 |
| SQL | `INSERT INTO billing.invoices (tenant_id, register_id, invoice_number, invoice_date, seller_company_id, buyer_company_id, total_amount, currency_code, status) RETURNING id, tenant_id, register_id, invoice_number, invoice_date, seller_company_id, buyer_company_id, total_amount, currency_code, status, document_id, created_at`. Find uses `register_id AND tenant_id`. List: `WHERE register_id = $1` |
| Target | `billing.invoices` |
| Required columns | Those listed. `id` defaults to `gen_random_uuid()` |
| Operation | `SELECT`, `INSERT` |
| Tenant predicate | Present on ensure/find. Absent on `listInvoices` |
| Company predicate | Seller and buyer are written from the parent register parties |
| Parent authorization | Ensure receives the tenant-scoped register. `listInvoices` is called with the register id only |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Package transaction for ensure; HTTP detail for the list |
| Reachability | HTTP closing-document create and HTTP register detail |
| Required authority | Invoices of the parent register tenant |
| Minimum proposed privilege | `SELECT` and `INSERT` on the listed columns. No `UPDATE` or `DELETE` |
| Required remediation | Add `tenant_id` to `listInvoices` |
| Acceptance | `B1-026` |

## Q-B-14 Acts

| Field | Value |
| --- | --- |
| Source | `ensureActTx` / `findActByRegisterTx`. List: `listActs` lines 536–540 |
| SQL | `INSERT` columns `tenant_id, register_id, act_number, act_date, seller_company_id, buyer_company_id, total_amount, currency_code, status`. `RETURNING` adds `service_description, document_id, created_at`. List: `WHERE register_id = $1` selecting those columns |
| Target | `billing.acts` |
| Required columns | Insert columns plus `service_description`, `document_id`, `created_at`, `id` for read |
| Operation | `SELECT`, `INSERT` |
| Tenant predicate | Present on ensure/find. Absent on `listActs` |
| Company predicate | Parties come from the parent register |
| Parent authorization | Same pattern as Q-B-13 |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Same as Q-B-13 |
| Reachability | HTTP act create and HTTP register detail |
| Required authority | Acts of the parent register tenant |
| Minimum proposed privilege | `SELECT` and `INSERT` on the listed columns. No `UPDATE` or `DELETE` |
| Required remediation | Add `tenant_id` to `listActs` |
| Acceptance | `B1-026` |

## Q-B-15 VAT invoices

| Field | Value |
| --- | --- |
| Source | `ensureVATInvoiceTx` / `findVATInvoiceByRegisterTx`. List: `listVATInvoices` lines 549–553 |
| SQL | `INSERT` columns `tenant_id, register_id, vat_invoice_number, vat_invoice_date, seller_company_id, buyer_company_id, amount_without_vat, vat_rate, vat_amount, amount_with_vat, status`. List selects those plus `document_id, created_at` `WHERE register_id = $1` |
| Target | `billing.vat_invoices` |
| Required columns | Those listed |
| Operation | `SELECT`, `INSERT` |
| Tenant predicate | Present on ensure/find. Absent on `listVATInvoices` |
| Company predicate | Parties come from the parent register |
| Parent authorization | Same pattern as Q-B-13 |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Same as Q-B-13 |
| Reachability | HTTP VAT-invoice create and HTTP register detail |
| Required authority | VAT invoices of the parent register tenant |
| Minimum proposed privilege | `SELECT` and `INSERT` on the listed columns. No `UPDATE` or `DELETE` |
| Required remediation | Add `tenant_id` to `listVATInvoices` |
| Acceptance | `B1-026` |

## Q-B-16 UPD documents

| Field | Value |
| --- | --- |
| Source | `ensureUPDTx` / `findUPDByRegisterTx`. List: `listUPDs` lines 562–566 |
| SQL | `INSERT` columns `tenant_id, register_id, upd_number, upd_date, seller_company_id, buyer_company_id, function_code, amount_without_vat, vat_rate, vat_amount, amount_with_vat, status`. The current call passes function code `СЧФДОП`. List selects those columns plus `document_id, created_at` `WHERE register_id = $1` |
| Target | `billing.upd_documents` |
| Required columns | Those listed |
| Operation | `SELECT`, `INSERT` |
| Tenant predicate | Present on ensure/find. Absent on `listUPDs` |
| Company predicate | Parties come from the parent register |
| Parent authorization | Ensure receives the tenant-scoped register. `GetDetailByTenant` checks the parent, then `listUPDs` reads by `register_id` only |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Same as Q-B-13 |
| Reachability | HTTP UPD create and HTTP register detail |
| Required authority | UPD rows of the parent register tenant |
| Minimum proposed privilege | `SELECT` and `INSERT` on the listed columns. No `UPDATE` or `DELETE` |
| Required remediation | Add `tenant_id` to `listUPDs` |
| Acceptance | `B1-026` |

## Q-B-17 Payment obligation lookup

| Field | Value |
| --- | --- |
| Source | `PaymentObligationLookupRepository.GetByBillingRegister` lines 35–38 |
| SQL | `SELECT id, tenant_id, source_id, status, original_amount, paid_amount, outstanding_amount FROM billing.payment_obligations WHERE tenant_id = $1 AND source_type = 'BILLING_REGISTER' AND source_id = $2` |
| Target | `billing.payment_obligations` |
| Required columns | `id`, `tenant_id`, `source_id`, `source_type`, `status`, `original_amount`, `paid_amount`, `outstanding_amount` |
| Operation | `SELECT` |
| Tenant predicate | `tenant_id = $1` |
| Company predicate | None in SQL |
| Parent authorization | `source_id` is the billing register id. Register sync uses this lookup and then updates the register, not the obligation row |
| Existing privileges | Shared login `freight`. Production repository SQL does not `INSERT` or `UPDATE` this table |
| RLS | Absent |
| Execution context | Request pool, paid-sync path |
| Reachability | Service payment sync. Inserts of obligations exist in integration tests, not in this production repository |
| Required authority | Read the obligation for the actor tenant and the register id. The billing login must not create or alter obligations |
| Minimum proposed privilege | `SELECT` on the eight columns. No `INSERT`, `UPDATE`, or `DELETE` |
| Required remediation | Column-level `SELECT` only. Worker login receives no privilege on this table |
| Acceptance | `B1-012`, `B1-029` |

## Q-B-18 Freight cost outbox

| Field | Value |
| --- | --- |
| Source | `freight_cost_outbox_queries.go` constants `insertFreightCostOutboxEventQuery`, `claimPendingFreightCostOutboxQuery`, `lockClaimedFreightCostOutboxQuery`, `markFreightCostOutboxPublishedQuery`, `releaseFreightCostOutboxWithRetryQuery`, `markFreightCostOutboxFailedQuery`, `countFreightCostOutboxPendingQuery`, `countFreightCostOutboxFailedQuery`, `oldestPendingFreightCostOutboxAgeQuery`. Callers: `InsertTx`, `ClaimPendingForPublisher`, `MarkPublished`, `ReleaseWithRetry`, `MarkFailed`, `OutboxGaugeSnapshot` |
| SQL | Insert writes `id, tenant_id, aggregate_type, aggregate_id, source_revision, event_type, schema_version, payload, status, attempts, available_at`. Claim selects `id, tenant_id, aggregate_type, aggregate_id, source_revision, event_type, schema_version, payload, status, attempts, available_at, locked_at, locked_by, published_at, last_error_code, created_at` `WHERE status = 'PENDING' AND available_at <= $1 AND (locked_at IS NULL OR locked_at < $2)` with `FOR UPDATE SKIP LOCKED` and no tenant predicate. Lock updates `locked_at, locked_by, attempts` by `id` and `status = 'PENDING'`. Publish, retry, and fail update `status, published_at, locked_at, locked_by, last_error_code, available_at` by `id`, `status`, and `locked_by`. Counts filter by `status` only |
| Target | `billing.freight_cost_outbox` |
| Required columns | Those named. Table unique key is `(tenant_id, event_type, aggregate_id, source_revision)` (`000055`) |
| Operation | `INSERT`, `SELECT`, `UPDATE` |
| Tenant predicate | Present on insert values. Absent on claim, lock, publish, retry, fail, and gauges |
| Company predicate | None |
| Parent authorization | Insert runs in the same transaction as the settlement or register mutation. Claim is a system-wide pending scan |
| Existing privileges | Shared login `freight` |
| RLS | Absent |
| Execution context | Mixed. `Emit*Tx` uses the request transaction. `outbox.Worker` uses the same pool when the worker is enabled (`cmd/server/main.go` lines 48–72) |
| Reachability | Insert is reached from settlement and register mutations. Claim, ack, retry, fail, and gauges are reached from the in-process worker. `OutboxGaugeSnapshot` has the repository method and the worker interface; the worker poll path calls claim, not the gauge, on each tick |
| Required authority | Defined in `B1_OUTBOX_WORKER_AUTHORITY.md`. The missing tenant predicate is a cross-tenant scheduling requirement of the worker and a boundary gap while the API login can run the same statements |
| Minimum proposed privilege | Split. `billing_runtime` gets `INSERT` on the insert columns only. `billing_outbox_worker`, if the controller accepts option A, gets the claim `SELECT` and the worker `UPDATE` columns only |
| Required remediation | Do not add a tenant predicate to the worker scan in this freeze. Do not grant the API login the claim `UPDATE` |
| Acceptance | `B1-027`, `B1-028`, `B1-029`, `B1-034` |

## Statement census

The families above include more than 29 SQL strings. The extra strings are members, not additional families:

| Member kept inside an existing family | Family |
| --- | --- |
| `listPackages` | `Q-B-12` |
| `listInvoices` | `Q-B-13` |
| `listActs` | `Q-B-14` |
| `listVATInvoices` | `Q-B-15` |
| `listUPDs` | `Q-B-16` |
| `sumItemTotals`, `sumItemTotalsTx`, and both triples of `SUM` subqueries | `Q-B-10` |
| `existingItem` | `Q-B-09` |
| Nine outbox constants | `Q-B-18` |
| Internal settlement and payable reads | `Q-B-01` and `Q-B-07` |

No `Q-XS-12` and no `Q-B-19` are allocated.
