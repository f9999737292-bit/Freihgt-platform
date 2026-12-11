# Analytics company isolation 0.4C

Policy A is the approved company scope for the eleven implemented operations KPIs.

`POLICY=A`

`IMPLEMENTATION_AUTHORIZED=YES`

`SERVER_OWNED_COMPANY_SCOPE=REQUIRED`

`RETURN_REDIRECT_COMPANY_LINK=UNVERIFIED`

`UNVERIFIED_COMPANY_LINK=FAIL_CLOSED`

`CROSS_COMPANY_ACCESS=DENIED`

`CROSS_TENANT_ACCESS=DENIED`

`AUTO_MERGE=NO`

`AUTO_DEPLOY=NO`

`INDEPENDENT_SECURITY_REVIEW=REQUIRED`

## Server-owned scope

The public route remains `GET /api/v1/analytics/kpis/{kpiId}`. The gateway confirms the JWT tenant, reads company membership from Identity, and resolves one scope:

- `PLATFORM_ADMIN` from a tenant-global Identity role (`company_id` absent) receives `TENANT`. A company-scoped platform role does not.
- One active `SHIPPER` membership with `SHIPPER_ADMIN` or `SHIPPER_LOGIST` receives `SHIPPER` for that company. `shipper_company_id` filters the current shipper population. It is not an immutable historical ownership record.
- `CARRIER_ADMIN`, `CARRIER_DISPATCHER`, and `CARRIER_ACCOUNTANT` are denied. `carrier_company_id` is a mutable current pointer and is not historical execution authority. Completed or reassigned carrier history stays `BLOCKED_SOURCE_MISSING`. The earlier carrier-success grant is withdrawn for this release.
- `PROCUREMENT_MANAGER` is denied for operations analytics. Canonical shipper shipment read is only `SHIPPER_ADMIN` and `SHIPPER_LOGIST` on a `SHIPPER` company (`companycontext.MembershipAllowsShipperShipmentRead`). A procurement role attached to a shipper company is not that relation.
- `FORWARDER_MANAGER` and `FINANCE_MANAGER` are denied for operations analytics.
- No qualifying company, more than one qualifying shipper company, or an unknown membership returns 403 `analytics company scope is not available`. A non-qualifying carrier membership does not deny the one qualifying shipper company and does not widen it to `TENANT`.
- Authentication disabled fails closed with 403. An empty user id with authentication enabled is 401. `DevTenantID` is not authority for these KPIs.

`analyticsrbac.AllowRead` remains the older broad list. It includes platform, procurement, shipper, forwarder, finance, and carrier roles and is not the operations grant. The 0.4F resolver does not call it. Freight-cost `PolicyBuyerAnalytics` is a separate product and is unchanged: procurement, forwarder, and finance keep their existing freight-cost permissions. Those amounts stay projections.

`X-Company-ID`, `X-Analytics-Scope`, `X-Analytics-Company-ID`, and query company identifiers supplied by the client are not authority. The gateway sets `X-Analytics-Scope` and, for shipper scope, `X-Analytics-Company-ID` on its own request to analytics-service. Analytics-service rejects `CARRIER` and any missing or invalid scope before it calls shipment-service. Shipment-service rejects `CARRIER` before the reader runs. `TENANT` together with a company id is 403.

Tenant SQL keeps `tenant_id = $1`. Shipper SQL keeps that predicate, requires `$2 = SHIPPER`, and filters `shipper_company_id = $3`. The company statement has no `carrier_company_id` authorization predicate. `carrier_company_id` remains only as the shipper population's carrier breakdown. Another tenant's rows stay excluded by `tenant_id` together with the shipper predicate.

The gateway caller token and the analytics source caller token are service credentials. After the credential and the service name are accepted, the internal scope headers are trusted as server-built. They are not cryptographically bound to the end user. Redirects are still refused through `httpredirect.Do`. The token does not gain a new privilege.

## Return and redirect

`transport.delivery_disposition_cases` has `operating_tenant_id`, `shipment_id`, `shipment_tenant_id`, `cargo_id`, and `disposition_type`. It has no shipper or carrier company column. The current `transport.shipments.carrier_company_id` is not a case-time company fact. That link is unverified.

Company-scoped reads do not query `delivery_disposition_cases`. The v2 source marks `dispositionScope=UNAVAILABLE` and returns zero case counts only as the absence of a measurement. Analytics denies `OPS_RETURN_CASES` and `OPS_REDIRECT_CASES` for `SHIPPER` with 403 and no KPI value. `CARRIER` is denied before that measurement. There is no tenant-wide fallback and no fabricated zero for a company user. A shipper request that arrives with `dispositionScope=TENANT`, or a tenant request that arrives without it, is 503. The v1 source contract stays the five-field tenant payload. A company scope on v1 is 403 before the reader runs.

`PLATFORM_ADMIN` keeps the existing tenant query, including the real case counts, and `dispositionScope=TENANT`.

## Unchanged KPI contract

The eleven KPI ids stay. `definitionVersion=1` stays. Punctuality is still `actual <= planned` with grace 0. A ratio with denominator 0 still has `value=null`. `dataFreshness.status` stays `UNKNOWN`. The three count KPIs stay `COMPLETE` where a company population exists. The eight punctuality KPIs stay `PARTIAL`. Company scope changes which shipment rows enter the population. It does not change the comparison.

`OPS_RETURN_CASES` and `OPS_REDIRECT_CASES` remain available only for tenant scope. They are not given a company formula.

GAP-C-001, GAP-C-002, GAP-C-005, GAP-B-001, and GAP-E-001 stay open. `CAR_PERFORMANCE_SCORE` stays unpublished. `DWH_IMPLEMENTED=NO`. No staging or production deploy is part of this change.

## Review gate

This document does not record an independent security review. That review is still required before merge. Merge and deploy are not authorized.
