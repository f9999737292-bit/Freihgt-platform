# Service authority profiles

Profiles are **authorization shapes**, not implemented roles. Consumption semantics intentionally differ for read vs write.  
Remediation R1 absorbs Agent B/C/G compatibility findings. `IMPLEMENTATION_AUTHORIZED=NO`.

## Party scopes (shared vocabulary)

| Scope | Meaning |
| --- | --- |
| BUYER_SCOPE | Server-owned buyer tenant/company bindings (e.g. shipment.tenant_id + buyer party columns as published for that family) |
| CARRIER_SCOPE | Server-owned operating tenant/company bindings (e.g. transport_execution.operating_tenant_id + carrier_company_id) |
| SYSTEM_WORKER_SCOPE | Dedicated system worker identity; not a human party selector |

Caller must **not** choose an arbitrary party scope. Path is determined by server-loaded rows and operation type.

Canonical Q-XS names from PR435 `B1_CANONICAL_QUERY_FAMILY_MATRIX.md` @ `229e75e8` (unchanged family numbers):

| Family | Title |
| --- | --- |
| Q-XS-01 | Shipment context |
| Q-XS-02 | Order pricing version |
| Q-XS-03 | Rate snapshot |
| Q-XS-04 | RFx award fallback |
| Q-XS-05 | Legacy POD existence |
| Q-XS-06 | Document link check |
| Q-XS-07 | Shipment status |
| Q-XS-08 | Company membership |
| Q-XS-09 | Global role codes |
| Q-XS-10 | Active company in tenant |
| Q-XS-11 | Company identity for registers |

## PROFILE_SHIPMENT_DECISION_WRITER

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Platform issuer path (Identity/Gateway-backed actor attestation) |
| AUTHORIZED_SERVICE | Decision Writer / shipment runtime only |
| AUTHORIZED_ACTOR_TYPE | `human` or typed `service_actor` — never ambient pool login |
| TENANT_SCOPE | Exact server-owned tenant from locked rows |
| COMPANY_SCOPE | Exact company_id where domain requires |
| OPERATION_SCOPE | Exact decision-writer operation code |
| OBJECT_SCOPE | **Required pins:** Execution ID, Revision ID, **Action ID**, shipment as applicable |
| ACTION_PIN | Action ID verified against locked action row; grant for one action ≠ another |
| FRESHNESS_REQUIREMENT | Post-lock fresh grant revalidation after last domain lock |
| REPLAY_POLICY | Single-use write consumption; spend unique |
| TRANSACTION_BINDING | Validate + consume inside writer txn; atomic with decision (see addendum) |
| DENY_BEHAVIOR | Fail closed; no partial decision write |
| CROSS_SERVICE | Shipment grant does **not** authorize Billing |

Caller-supplied action ID is a **claim**, not authority (**C-SDA-MED-002**).

## PROFILE_BILLING_CROSS_SCHEMA_READ

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Billing authority issuer (not runtime consumer) |
| AUTHORIZED_SERVICE | Billing runtime LOGIN only (not outbox, not shipment) |
| AUTHORIZED_ACTOR_TYPE | `human` or typed job actor for that family |
| TENANT_SCOPE / COMPANY_SCOPE | **Party-specific** — see per-family table; not a single universal column |
| OPERATION_SCOPE | One operation code per Q-XS family; no broad cross-schema SELECT |
| OBJECT_SCOPE | Family object pins from server-loaded rows |
| DB_PRIVILEGES | **EXECUTE** on that family's approved function only |
| FRESHNESS_REQUIREMENT | Txn-bound validation after domain locks for that family |
| REPLAY_POLICY | `txn_bound_read` — no permanent write spend |
| TRANSACTION_BINDING | Inside billing transaction (AUTH-C006) |
| DENY_BEHAVIOR | Fail closed / empty; never widen predicate |

Does **not** block independent B1B-1 predicate remediation (`AUTH-C010`).

### Per-family party binding (G-SDA-MED-001)

| Family | Party rule |
| --- | --- |
| Q-XS-01 | BUYER_SCOPE uses shipment.tenant_id (+ buyer bindings as published). CARRIER_SCOPE uses operating_tenant_id + carrier_company_id. One exact tenant column does not express both. |
| Q-XS-02 | Follow priced order's shipment party from Q-XS-01 path |
| Q-XS-03 | Same buyer vs carrier split as Q-XS-01; object = rate snapshot bound to locked shipment |
| Q-XS-04 | Award's RFx party; does not authorize shipment/document reads |
| Q-XS-05 | Server-loaded DELIVERY action/evidence after FOR SHARE; **must not** EXECUTE 000108 |
| Q-XS-06 | Document id; company includes owner_company_id after documents FOR SHARE; Document JWT audience remains document-service |
| Q-XS-07 | Shipment id; tenant follows Q-XS-01 party split |
| Q-XS-08 | Human actor; membership pair tenant+company |
| Q-XS-09 | Human actor; global role codes; does not substitute Q-XS-08 |
| Q-XS-10 | Tenant + company both required; inactive denies |
| Q-XS-11 | Tenant + register customer/contractor company; does not authorize register mutation |

## PROFILE_BILLING_PROTECTED_WRITE

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Dedicated Billing Authority issuer path |
| AUTHORIZED_SERVICE | Billing runtime (not outbox) |
| AUTHORIZED_ACTOR_TYPE | Typed actor with financial write attestation |
| TENANT_SCOPE / COMPANY_SCOPE | Exact server-owned; party path as settlement/register requires |
| OPERATION_SCOPE | Exact financial write op codes |
| OBJECT_SCOPE | Register/invoice/line/settlement pins |
| FRESHNESS_REQUIREMENT | After billing domain locks including evidence where required; then grant |
| REPLAY_POLICY | Single-use; settlement idempotency separate from grant spend |
| TRANSACTION_BINDING | Mandatory; spend + financial effect same txn |
| DENY_BEHAVIOR | Fail closed; no unauthorized financial effect |

## PROFILE_DOCUMENT_MUTATION

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Existing WriteAuthority issuer |
| AUTHORIZED_SERVICE | Document service / document_runtime |
| DOCUMENT_GRANT_REUSE | `DOCUMENT_PROFILE_ONLY` |
| DOCUMENT_GRANT_NON_EXPANSION | YES |
| OWNERSHIP_PROOF_IS_ACTOR_AUTHORIZATION | NO |
| WRITE_GRANT_SPENT_IS_SHARED_SCOPED_GRANT | NO |
| DIRECT_SQL_AUTHORITY_RESIDUAL_CLOSED | NO |
| GRANT-018 / 019 / 020 | OPEN / PARTIAL / OPEN |
| OPERATION_SCOPE | Document mutation ops only — **no auto-expand** to Billing/Shipment |
| EXTERNAL_EFFECTS | Object-storage mutations are **outside** PostgreSQL atomicity; SQL rollback does not prove object rollback; separate recovery/idempotency required |
| DENY_BEHAVIOR | Fail closed |

Document runtime must **not** mint grants for other services. Document JWT is not Billing/Shipment SQL authority (AUTH-033).

## PROFILE_OUTBOX_SYSTEM_WORKER

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Outbox/system issuer — separate from human grants |
| AUTHORIZED_SERVICE | Billing outbox worker LOGIN only |
| AUTHORIZED_ACTOR_TYPE | `system_worker` fixed job type |
| PROCESS_ISOLATION | Dedicated process **required**; two pools in one process **insufficient** |
| CREDENTIAL / POOL | Dedicated secret; outbox pool only |

### OUTBOX_CLAIM_SYSTEM_AUTHORITY (G-SDA-MED-002)

Cross-tenant claim scan (`FOR UPDATE SKIP LOCKED` without tenant predicate) is allowed **only** for this worker identity within claim/status/lease operations.

### OUTBOX_PER_MESSAGE_AUTHORITY

After the row is locked, processing binds to that row's actual tenant, aggregate, and operation.

### Allowed operations

Claim; status/lease updates for the claimed id (status, lock, attempts, published_at, last_error_code as designed).

### Forbidden

Arbitrary human impersonation; financial mutation; Q-XS functions; grant mint; tenant mutation; payload mutation; aggregate identity mutation; event type mutation; shared freight fallback.
