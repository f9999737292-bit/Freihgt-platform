# B1A billing repository predicate contract

Scope: `Q-B-08`, `Q-B-10`, `Q-B-12` .. `Q-B-16`, and finding `J-A2G2-B1-LOW-001`.

This is a design for a later change. No repository code is modified in B1A.

`J-A2G2-B1-LOW-001` status: `DESIGN_PROPOSED`. Runtime status stays open. `PUBLIC_IDOR_CONFIRMED=NO`.

## What the code does today

`BillingRegisterRepository.GetByID` selects `billing.billing_registers` by `id` and `deleted_at IS NULL`. It does not take `tenant_id`.

`GetDetail` calls `GetByID`, then `ListItems(id, reg.TenantID)` using the tenant discovered from that row, then `listPackages`, `listInvoices`, `listActs`, `listVATInvoices`, and `listUPDs` with the register id only.

`GetDetailByTenant` calls `GetByIDAndTenant`, then `ListItems(id, tenantID)`, then the same five lists with the register id only.

`BillingRegisterService.GetByID` calls `GetDetailByTenant` and then `ValidateBillingRegisterAccess` with the actor company and actor kind. The HTTP handler calls that service method with `actor.TenantID` from `X-Tenant-ID`.

`BillingRegisterService.List` forces `tenant_id` from the actor and forces `customer_company_id` or `contractor_company_id` from the actor company.

No production caller of repository `GetDetail` was found. The method remains on the repository and on the service store interface, with test doubles. That is not proof of a public IDOR. The child lists are reached from the HTTP detail path after the parent tenant check. Their SQL still has no tenant predicate. A login that can run SQL directly can call the unscoped form. A tenant predicate in application SQL would still not be database-level isolation against the shared `freight` login.

`Q-B-10` sums `billing.billing_register_items` by `register_id` in:

- `sumItemTotals`
- `sumItemTotalsTx`
- the three subqueries in `includeSettlementInRegisterTx`
- the three subqueries in `recalculateRegisterTotalsTx`

The outer register update in those flows carries `tenant_id`. The sum does not.

`Q-B-09` includes `existingItem`, which selects an item by `register_id` and `shipment_id` without `tenant_id`. That statement is remediated with the item family, in the same later change.

## Proposed repository surface

Tenant-scoped reads:

- `GetByID(ctx, id, tenantID)` replaces the current one-argument `GetByID`. The SQL is today's `GetByIDAndTenant` predicate: `id`, `tenant_id`, `deleted_at IS NULL`.
- `GetDetail(ctx, id, tenantID)` replaces the one-argument `GetDetail`. It calls the tenant-scoped parent read first.
- Remove the unscoped methods from the repository interface so a later caller cannot compile against them.
- Keep `ValidateBillingRegisterAccess` in the service after the parent load. Company authorization stays an application check on top of the tenant predicate. It is not a substitute for the predicate.

Parent ownership:

- Child helpers run only after the parent `GetByID` with `tenantID` has returned a row.
- If the parent is missing, return not-found and do not run the child queries.
- The tenant passed to children is the tenant argument that selected the parent, and it must equal `parent.tenant_id`.

Child lists, each gaining `tenantID`:

- `listPackages(ctx, registerID, tenantID)` adds `AND tenant_id = $2`.
- `listInvoices(ctx, registerID, tenantID)` adds `AND tenant_id = $2`.
- `listActs(ctx, registerID, tenantID)` adds `AND tenant_id = $2`.
- `listVATInvoices(ctx, registerID, tenantID)` adds `AND tenant_id = $2`.
- `listUPDs(ctx, registerID, tenantID)` adds `AND tenant_id = $2`.
- `ListItems` already has `tenant_id`. It stays tenant-scoped.

Sums:

- `sumItemTotals(ctx, registerID, tenantID)` and `sumItemTotalsTx` add `AND tenant_id = $2`.
- Each of the six scalar subqueries adds the same predicate, using the tenant already in scope in that transaction.

Item lookup:

- `existingItem` adds `AND tenant_id = $3`.

Safe list access:

- Register `List` keeps `tenant_id` as a required filter.
- Buyer list keeps forcing `customer_company_id` to the actor company.
- Carrier list keeps forcing `contractor_company_id` to the actor company.
- A query company that disagrees with the actor company stays forbidden, as the service already does.

Denial for a foreign register id:

- Parent select returns no row.
- Child lists are not executed.
- If a child statement is executed with the caller's tenant and another tenant's register id, `tenant_id` mismatch returns an empty child set.
- The HTTP response stays the current not-found for a missing parent. It does not return the other tenant's packages, invoices, acts, VAT invoices, UPDs, items, or totals.

## What this design does not claim

A repaired predicate stops the current repository methods from loading a foreign register when they are called with the actor tenant. It does not stop the shared `freight` login from issuing different SQL. That boundary is the dedicated login and the grants in `B1_DEDICATED_LOGIN_PRIVILEGE_MATRIX.md`.

No test in this stage has executed the denial. `B1-025` and `B1-026` remain `NOT_RUN`.

`J-A2G2-B1-LOW-001_DESIGN_STATUS=DESIGN_PROPOSED_RUNTIME_OPEN`
