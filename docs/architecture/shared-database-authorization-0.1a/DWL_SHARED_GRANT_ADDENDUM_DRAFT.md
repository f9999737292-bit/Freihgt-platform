# DWL-specific shared grant addendum (DRAFT)

Publication target: Decision Writer Lock module (separate task; **do not edit PR432 docs here**).  
Status: `PROPOSED_NOT_RUN` / architecture draft only.  
Prerequisite: AUTH-0.1B + J; required before AUTH-0.3B writer EXECUTE.

## Purpose

Bridge OPTION_B scoped grants with DWL C-001..011 so shared grant closes confused-deputy residual without treating locked-row match as actor authority.

## Mandatory shipment grant bindings (C-SDA-MED-002)

| Binding | Rule |
| --- | --- |
| Execution ID | From locked execution row |
| Revision ID | From locked revision row |
| Action ID | From locked action row (`FOR NO KEY UPDATE`) |
| Operation | Exact decision-writer operation code |
| Tenant | Server-owned operating/shipment tenant as DWL requires |
| Company | Server-owned company where required |
| Actor | Attested actor; not pool login |
| Service audience | Shipment / decision-writer only |

Caller-supplied action ID is a **claim**. Grant for one action does not authorize another. Shipment grant does not authorize Billing.

## Atomic effects (C-SDA-MED-003 / J-DWL-R2-MED-001)

In one PostgreSQL transaction (same visibility as protected decision):

1. Scoped grant consumption (spend)
2. Transaction marker (if used; **not** actor authority; `xact_id` ≠ actor)
3. Protected decision row
4. Idempotency / command acceptance record as applicable

Rules:

- SAVEPOINT rollback of protected result **must** roll back spend (no autonomous spent grant with missing decision).
- Full txn rollback frees grant for legitimate retry under policy.
- Nested subtransactions must not commit spend while rolling back decision.
- Concurrent consumption: unique spend; second fails closed.
- Unknown commit outcome: client uses shipment command idempotency; must not mint broader grant.
- Whole txn retry: full lock order + post-lock grant revalidation.
- Grant expiry / revocation during lock wait: re-check after last domain lock; deny if expired/revoked.
- Distinguish cancel of protected result vs correct grant release on full rollback.

**Not claimed proven** until PostgreSQL tests (AUTH-016/029; C-DWL-032/053).

## Owner (C-SDA-LOW-001 / J-DWL-R2-MED-002)

Restricted POD / Decision Writer function owner is a **dedicated NOLOGIN** principal.  
`freight_migrations` is **not** the proposed restricted-function owner.  
Migration administrator remains a separate break-glass identity.

## Idempotency separation

| Store | Purpose |
| --- | --- |
| `transport.transport_execution_commands` | Shipment command idempotency `(operating_tenant_id, idempotency_key)` |
| Future scoped-grant spend | Shared grant consumption |
| `documents.write_grant_spent` | Document JWT only |
| Billing settlement idempotency | Billing only |

Unique key alone without authorization tuple + request binding is insufficient for all replay scenarios.

## Alignment matrices

| Matrix | Status |
| --- | --- |
| C-DWL-001..053 | Published DWL specs; not run here |
| AUTH-001..035 | Shared specs; not run here |
| This addendum | Draft for separate DWL module publication |

## Canonical R2 mapping (from Agent C confirmed report)

| ID | Meaning |
| --- | --- |
| J-DWL-R2-MED-001 | SAVEPOINT_MARKER_ROLLBACK |
| J-DWL-R2-MED-002 | FREIGHT_MIGRATIONS_OWNER |
| J-DWL-R2-MED-003 | ACTION_BINDING |
| J-DWL-R2-LOW-001 | MARKER_RETENTION |
| J-DWL-R2-LOW-002 | ACCEPTANCE_MATRIX_TRACEABILITY |

Original J R2 body reviewed at `27f6c12c` (Agent C). Exact strings not in git search → cite C report as mapping source.
