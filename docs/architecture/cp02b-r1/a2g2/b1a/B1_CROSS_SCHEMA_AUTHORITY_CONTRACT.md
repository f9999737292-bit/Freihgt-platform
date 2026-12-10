# B1A cross-schema authority contract

Scope: `Q-XS-01` .. `Q-XS-11` from `B1_CANONICAL_QUERY_FAMILY_MATRIX.md`.

This contract selects the access model. It does not create functions, roles, or grants.

`CROSS_SCHEMA_GRANTS_APPROVED=NO`
`TABLE_WIDE_GRANTS_APPROVED=NO`
`BROAD_CROSS_TENANT_SELECT_APPROVED=NO`
`SECURITY_DEFINER_IMPLEMENTED=NO`

Direct column `SELECT` is not the approved model. A column grant lets the login read every row in those columns. Application `tenant_id = $header` does not change that.

## Model

Each family is reached through one restricted function owned by the existing migration role `freight_migrations`.

Shared function rules:

1. `freight_migrations` is `NOLOGIN`. The billing login is not a member of it and cannot `SET ROLE` to it.
2. The function is `SECURITY DEFINER`, `search_path = pg_catalog`, uses schema-qualified names, and contains no dynamic SQL.
3. `REVOKE ALL` from `PUBLIC`. `EXECUTE` is proposed only for `billing_runtime`.
4. The function does not read `current_setting` for tenant, company, or user. A custom GUC is forgeable by the session that can `SET` it. Forged GUC context is rejected by ignoring GUCs (`B1-033`).
5. UUID arguments are candidate selectors. The function loads the source row by its key and applies the predicate to stored columns. A candidate that disagrees with the stored tenant returns no row. Unknown and unauthorized stay indistinguishable where the caller already receives not-found.
6. The billing login receives `USAGE` on `transport`, `rfx`, `documents`, and `core` only so it can execute these functions. It receives no table privilege in those schemas.
7. `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` (`000108`) stays revoked for this login.

Header authentication remains at the gateway. `X-Tenant-ID`, `X-User-ID`, `X-Company-ID`, and `X-Actor-Kind` are not database authority. Passing them into a function does not make them trusted. The database boundary that this contract can enforce on one shared login is:

- no table `SELECT`;
- no honor of a session GUC;
- no row whose stored tenant disagrees with the candidate;
- no `SET ROLE` to the function owner or to `freight`.

The residual, named `ARGUMENT_IDENTITY_RESIDUAL`, is that a caller who already knows a victim tenant id and the source key can pass those values into the function. Closing that residual requires a credential bound to one tenant, which Decision 005 does not create. B1A does not treat the residual as database isolation. Controller acceptance of the function model includes this residual or a later replacement. Until that acceptance, no `EXECUTE` is granted.

`shipment_runtime` grants on documents, awards, orders, shipments, and core tables stay with `shipment_runtime`. `billing_runtime` is not a member of `shipment_runtime`, `document_runtime`, `company_runtime`, or `freight`.

## Q-XS-01 Shipment context

Proposed function: `transport.billing_shipment_context(p_shipment_id uuid, p_candidate_tenant uuid, p_actor_company uuid)`.

Authorization context:

- Load `transport.shipments` by `p_shipment_id` where `deleted_at IS NULL`.
- Return `id`, `transport_order_id`, `status`, `carrier_company_id`, and the row's `tenant_id` only when `shipments.tenant_id = p_candidate_tenant`.
- Return no row when the candidate tenant differs. That is the foreign-tenant shipment denial (`B1-021`).
- Do not filter this function by `shipments.tenant_id = actor operating tenant`. Carrier and buyer admission for the protected path stays the frozen Decision 004 rule and is not implemented here.
- Company is checked in the database only as equality against the stored `carrier_company_id` when the caller asks for the carrier side. Buyer equality depends on Q-XS-03 or Q-XS-04 and is not inferred from `shipments.shipper_company_id`.

The function does not read executions, revisions, actions, or decisions.

## Q-XS-02 Order pricing

Proposed function: `transport.billing_order_pricing_version(p_order_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Load `transport.transport_orders` by id.
- Return `pricing_model_version` only when the order's `tenant_id` equals `p_candidate_tenant` and `deleted_at IS NULL`.
- The order id must be the `transport_order_id` returned by Q-XS-01 for the same shipment. The function itself checks the order row. The service must pass that id, not a client-chosen order that skipped the shipment read.
- No `UPDATE` of order status or version.

## Q-XS-03 Rate snapshot

Proposed function: `transport.billing_rate_snapshot(p_order_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Load `transport.transport_order_rate_snapshots` for `transport_order_id = p_order_id`.
- Return `id`, `buyer_company_id`, `carrier_company_id`, `total_amount`, `currency_code`, `pricing_source`, `award_link_id` only when the snapshot `tenant_id` equals both `p_candidate_tenant` and the order row's `tenant_id`.
- A snapshot whose tenant differs is a foreign commercial snapshot and returns no row (`B1-022`).
- `total_amount` remains the commercial principal. This contract does not change rounding or VAT.

## Q-XS-04 RFx award

Proposed function: `rfx.billing_award_fallback(p_order_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Load `rfx.rfx_award_transport_orders` for `transport_order_id` and `tenant_id = p_candidate_tenant`.
- Return `id`, `buyer_company_id`, `carrier_company_id`, `amount`, `currency_code` only when that tenant equals the order row's `tenant_id`.
- The service calls this function only when Q-XS-02 is not `SNAPSHOT_V1`, matching today's branch. The function does not grant table `SELECT` on awards.
- No `INSERT`, `UPDATE`, or `DELETE`.

## Q-XS-05 Legacy POD existence

Proposed function: `documents.billing_legacy_pod_exists(p_shipment_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return true only when a `documents.documents` row has `tenant_id = p_candidate_tenant`, `related_entity_type = 'SHIPMENT'`, `related_entity_id = p_shipment_id`, `document_type = 'POD'`, and `deleted_at IS NULL`.
- The shipment's stored tenant must equal `p_candidate_tenant`. The function checks that by reading the shipment key through the Q-XS-01 rule, or by requiring the caller to have just received that context. The document tenant is the document row's tenant, not the header by itself.
- Document status is not part of this predicate. That preserves flag-off `HasPOD`. This boolean is not protected evidence and is not `000108`.
- No read of `pod_delivery_action_evidence`, upload intent, document versions, or file bytes.

## Q-XS-06 Document validation

Proposed function: `documents.billing_shipment_document_link(p_document_id uuid, p_shipment_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return true only when the document id exists, `deleted_at IS NULL`, `related_entity_type = 'SHIPMENT'`, `related_entity_id = p_shipment_id`, and the document `tenant_id` equals both `p_candidate_tenant` and the shipment row's `tenant_id`.
- A document in another tenant, or a document linked to another shipment, returns false (`B1-023`).
- Owner company is not compared with the carrier. Decision 003 already says evidence owner equals document owner, and document owner is not required to equal the carrier. This legacy link check does not add that rule and does not become the protected evidence check.
- No `UPDATE` of `document_status`, `deleted_at`, or `owner_company_id`.

## Q-XS-07 Shipment status

Proposed function: `transport.billing_shipment_status(p_shipment_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return `status` only when `transport.shipments.tenant_id = p_candidate_tenant` and `deleted_at IS NULL`.
- Same foreign-tenant denial as Q-XS-01 (`B1-021`).
- The billing login cannot set `FINANCIALLY_CLOSED` or any other shipment status. Shipment financial status remains shipment-service owned.

## Q-XS-08 Company membership

Proposed function: `core.billing_user_company_memberships(p_user_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return `companies.id`, `companies.company_type`, and aggregated `roles.code` for rows where membership `tenant_id = p_candidate_tenant`, `user_id = p_user_id`, membership is `ACTIVE` and not deleted, and the company is `ACTIVE` and not deleted.
- Joins keep `company.tenant_id = membership.tenant_id` and `user_roles.tenant_id = membership.tenant_id`.
- `legal_name` may be used to sort and is not returned.
- A user id or tenant id that has no active membership returns an empty set (`B1-024`). The function does not list other users.
- The service still rejects a header company that is absent from this result. Platform admin does not skip that membership requirement.

## Q-XS-09 Global role codes

Proposed function: `core.billing_user_role_codes(p_user_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return distinct `roles.code` for `user_roles.tenant_id = p_candidate_tenant` and `user_roles.user_id = p_user_id`, with `roles.deleted_at IS NULL`.
- No company predicate, because `PLATFORM_ADMIN` detection uses codes that are not tied to one company in this query.
- The result authorizes nothing by itself. `ResolveTrustedSettlementActor` still requires a matching company membership from Q-XS-08.
- Empty result for an unknown user (`B1-024`).

## Q-XS-10 Active company

Proposed function: `core.billing_company_active(p_company_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return true only when `core.companies.id = p_company_id`, `tenant_id = p_candidate_tenant`, `deleted_at IS NULL`, and `status = 'ACTIVE'`.
- A company that exists in another tenant, or that is not active, returns false (`B1-024`).

## Q-XS-11 Company identity

Proposed function: `core.billing_company_exists(p_company_id uuid, p_candidate_tenant uuid)`.

Authorization context:

- Return true only when `core.companies.id = p_company_id`, `tenant_id = p_candidate_tenant`, and `deleted_at IS NULL`.
- This predicate matches today's `CompanyExists`. It does not add `status = 'ACTIVE'`. Q-XS-10 keeps that stricter check.
- Register create uses this result for the customer and contractor ids. A company id from another tenant returns false and the service keeps the current not-found behavior (`B1-024`).

## What the billing login still cannot do

The functions above do not authorize:

- `SELECT` on `transport.transport_executions`, `transport.transport_execution_revisions`, `transport.transport_execution_actions`, or `transport.transport_execution_pod_requirement_decisions`;
- `SELECT` on `documents.pod_delivery_action_evidence` or `documents.pod_delivery_action_upload_intent`;
- `UPDATE`, `INSERT`, or `DELETE` on `documents.documents` or `transport.shipments`;
- `EXECUTE` of `transport.pod_completed_delivery_evidence_exists`;
- the B2 decision-writer lock or the B2 protected reader.

Agent C's decision-writer work stays outside this contract. See `B1_IMPLEMENTATION_AND_ROLLBACK_PLAN.md`.
