# Scoped grant architecture

## Options compared

| Dimension | A Server-issued verifiable context (JWT/capability) | B Database-owned scoped grant | C Independently enforced session binding | D Existing approved equivalent |
| --- | --- | --- | --- | --- |
| Issuer trust | App issuer + crypto | App issuer inserts row; DB owns row | Pool/session binder | Case-by-case |
| Actor authority | Claims | Columns + revalidation | Session principal | Mixed |
| Tenant/company isolation | Claims + app recheck | Columns compared to locked rows | Principal↔tenant map | Predicates |
| Direct SQL | Weak unless paired with DB check | Strong if consumer lacks DML | Medium | Weak today |
| Compromised app | Can mint if issuer key present | Consumer cannot mint; issuer process still critical | Session map forge risk | High |
| Token/grant forgery | Crypto | Insert ACL + integrity | Session spoof | High |
| Expiration / revocation | exp + app | Columns + revoke flag | Session TTL | Partial |
| Replay / concurrent consume | Needs spend store | Native unique spend | Hard | Partial (doc ledger) |
| Txn rollback | App+DB spend must align | Same txn as protected op | Session may outlive txn | Doc pattern OK |
| Pool reuse | Stateless token OK | Grant id passed per op | Dangerous if ambient | Varies |
| Cross-service | Good transport | Shared schema needed | Per-login maps | Fragmented |
| Ops / perf | Low DB cost | Extra row ops | Complex | Lowest short-term |
| Failure handling | Fail closed verify | Fail closed missing grant | Fail closed unbound | Fail closed uneven |

### OPTION_A

**Pros:** Already implemented as WriteAuthorityGrant.v1; good HTTP transport; short TTL; request binding.  
**Cons:** Alone does not stop direct SQL; verification in app can be skipped by compromised process with table DML; not sufficient for Decision Writer / Billing definer paths.

### OPTION_B (recommended)

**Pros:** Database is source of truth for authorization rows; runtime consumers can be denied INSERT/UPDATE on grant tables; consumption/replay live in the same transaction as the protected operation; closes the gap Agent G highlighted for Billing and aligns with Agent C’s need that locked-row match ≠ actor authority.  
**Cons:** Requires new shared schema + dedicated identities; higher ops complexity; issuer process still sensitive.

### OPTION_C

**Pros:** Strong if each tenant had a distinct LOGIN.  
**Cons:** Connection pools, SET ROLE confused-deputy, and multi-tenant workers make this unsafe as the *sole* model; rejected as primary.

### OPTION_D

**Pros:** Fast.  
**Cons:** Current equivalents are incomplete and service-specific; treating them as done recreates incompatible mechanisms.

## Recommended model: OPTION_B

**Controller status:** `AUTH-C001` — accepted for **architecture review only**. Not implementation-authorized.

A **database-owned scoped grant** row is the authorization context for protected PostgreSQL operations. Application services may *request issuance*; only a trusted issuer principal (or issuer path) may insert. Runtime service logins:

- MAY read/consume according to policy,
- MUST NOT create, modify, expand, change tenant/actor, extend expiry, reset consumption, or delete revocation (`AUTH-C002`).

### Trusted issuer boundary (design gate)

| Element | Requirement |
| --- | --- |
| TRUSTED_ISSUER_IDENTITY | Dedicated issuer — not runtime consumers |
| ISSUER_AUTHENTICATION_SOURCE | Gateway/Identity verified attestation |
| AUTHORITATIVE_MEMBERSHIP_SOURCE | Server membership APIs — **not** caller-supplied IDs alone |
| GRANT_CREATION_AUTHORITY | Issuer-only |
| GRANT_STORAGE_OWNER | Restricted NOLOGIN |
| RUNTIME_CONSUMER_PRIVILEGES | Validate/consume only |
| GRANT_REVOCATION_AUTHORITY | Issuer/dedicated revoke path |
| ISSUER_COMPROMISE_BOUNDARY | Mint abuse until credential/key rotation; consumers cannot forge rows without issuer ACL; superuser out of scope |

**Implementation blocker:** shared multi-service trusted issuer boundary is not yet proven on main.

### Grant fields (logical)

| Field | Purpose |
| --- | --- |
| grant_id | Primary key |
| issuer_identity | Trusted issuer |
| audience_service | Exact consumer service |
| tenant_id / company_id | Scope |
| actor_id / actor_type | User or system worker subtype |
| operation | Exact operation code |
| object_type / object_id / object_binding | Object scope JSON/pins |
| authz_version | Schema/version of authority rules |
| issued_at / expires_at | Freshness |
| revoked_at | Revocation |
| consumption_policy | `single_use_write` / `txn_bound_read` / `worker_batch` |
| spend_identity | jti or hash for replay |
| request_binding_hash | Optional HTTP binding |
| status | issued / spent / revoked / expired |

### Forbidden consumer abilities

Create grant; Modify grant; Expand scope; Change tenant; Change actor; Extend expiration; Reset consumption; Delete revocation.

### Relationship to Document Write Grant

Document WriteAuthorityGrant.v1 remains the HTTP capability / **Document profile only** (`AUTH-C004`).  
`WRITE_GRANT_SPENT_IS_SHARED_SCOPED_GRANT=NO`. Document JWT is not a universal grant.

A later implementation stage may keep verifying the JWT at the document edge and using `write_grant_spent` without auto-expanding Document operations to Billing/Shipment writers.

**External object storage:** PostgreSQL transaction rollback does not prove object-storage mutation rollback; Document profile requires separate recovery/idempotency for external effects.

### Non-universal privileged functions

No single “do anything if grant exists” function. Each profile maps to a minimized entrypoint (Decision Writer function, Billing family functions, Document protected writes, Outbox worker statements) that validates the grant inside the transaction.
