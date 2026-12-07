# Service authority profiles

Profiles are **authorization shapes**, not implemented roles. Consumption semantics intentionally differ for read vs write.

## PROFILE_SHIPMENT_DECISION_WRITER

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Platform issuer path (Identity/Gateway-backed actor attestation) writing grant rows |
| AUTHORIZED_SERVICE | Decision Writer / shipment runtime only |
| AUTHORIZED_ACTOR_TYPE | `human` or explicitly typed `service_actor` — never ambient pool login |
| TENANT_SCOPE | Exact tenant_id; must match locked shipment/revision rows |
| COMPANY_SCOPE | Exact company_id where domain requires company binding |
| OPERATION_SCOPE | Exact decision-writer operation code (per C-001..007 surface) |
| OBJECT_SCOPE | Shipment + revision pins; locked-row match alone ≠ authority |
| FRESHNESS_REQUIREMENT | Post-lock fresh grant revalidation inside txn |
| REPLAY_POLICY | Single-use write consumption; spend unique |
| TRANSACTION_BINDING | Validate + consume inside writer transaction after A2G2 lock order |
| DENY_BEHAVIOR | Fail closed; no partial decision write |

Aligns with Agent C: grant proves actor may perform the specific decision-writer operation; confused-deputy residual not accepted.

## PROFILE_BILLING_CROSS_SCHEMA_READ

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Billing authority issuer (dedicated; not runtime consumer) |
| AUTHORIZED_SERVICE | Billing runtime login only |
| AUTHORIZED_ACTOR_TYPE | `human` or typed job actor for the query family |
| TENANT_SCOPE | Exact tenant |
| COMPANY_SCOPE | Exact company when predicate family requires it |
| OPERATION_SCOPE | Named query family (Q-XS-01..11 mapped one-to-one or tighter) — **no broad cross-schema SELECT** |
| OBJECT_SCOPE | Row predicates / id lists for that family only |
| FRESHNESS_REQUIREMENT | Session or txn-bound validity window; shorter for sensitive joins |
| REPLAY_POLICY | Read grants may be multi-use within expiry **or** txn-bound; not write-spend |
| TRANSACTION_BINDING | Optional; prefer validate on each protected statement batch |
| DENY_BEHAVIOR | Empty result / exception — never widen predicate |

Does not block independent B1B-1 predicate remediation without a concrete dependency.

## PROFILE_BILLING_PROTECTED_WRITE

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Dedicated Billing Authority Owner / issuer path |
| AUTHORIZED_SERVICE | Billing runtime (not outbox worker) |
| AUTHORIZED_ACTOR_TYPE | Typed actor with financial write privilege attestation |
| TENANT_SCOPE | Exact |
| COMPANY_SCOPE | Exact |
| OPERATION_SCOPE | Exact financial write op codes |
| OBJECT_SCOPE | Register/invoice/line pins as applicable |
| FRESHNESS_REQUIREMENT | Post-lock fresh read (register-before-authority / A2G2 alignment) |
| REPLAY_POLICY | Single-use; idempotent request key |
| TRANSACTION_BINDING | Mandatory inside write txn |
| DENY_BEHAVIOR | Fail closed; **no unauthorized financial effect** |

## PROFILE_DOCUMENT_MUTATION

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Existing WriteAuthority issuer (reusable) |
| AUTHORIZED_SERVICE | Document service / document_runtime |
| AUTHORIZED_ACTOR_TYPE | Human/service as today |
| TENANT_SCOPE | From grant + ownership checks |
| COMPANY_SCOPE | As ownership model requires |
| OPERATION_SCOPE | Existing document mutation ops only — **no auto-expand** |
| OBJECT_SCOPE | Document / grant object binding |
| FRESHNESS_REQUIREMENT | JWT TTL + spend ledger |
| REPLAY_POLICY | Existing spent/idempotency tables; GRANT-018/019/020 remain open items |
| TRANSACTION_BINDING | Existing document txn boundaries |
| DENY_BEHAVIOR | Fail closed |

## PROFILE_OUTBOX_SYSTEM_WORKER

| Attribute | Value |
| --- | --- |
| TRUSTED_ISSUER | Outbox/system issuer — separate from human actor grants |
| AUTHORIZED_SERVICE | **Billing outbox worker login only** (process isolation) |
| AUTHORIZED_ACTOR_TYPE | `system_worker` with fixed job type — **not** arbitrary user impersonation |
| TENANT_SCOPE | Explicit per-message tenant; no wildcard “all tenants” |
| COMPANY_SCOPE | As message payload + grant pins |
| OPERATION_SCOPE | Outbox consume / projection apply codes only |
| OBJECT_SCOPE | Message id / aggregate pins |
| FRESHNESS_REQUIREMENT | Per-batch or per-message grant |
| REPLAY_POLICY | Worker-safe idempotent consume; not human write spend |
| TRANSACTION_BINDING | Inside outbox processing txn |
| DENY_BEHAVIOR | Skip/fail message; never fall through to freight shared login |

System worker authority does **not** authorize arbitrary operations on behalf of any user.
