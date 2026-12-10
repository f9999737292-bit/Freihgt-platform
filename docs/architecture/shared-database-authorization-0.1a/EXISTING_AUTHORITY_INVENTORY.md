# Existing authority inventory

Baseline `5b157876`. Status labels: `IMPLEMENTED`, `PARTIAL`, `DOC_ONLY`. Project docs alone are never `IMPLEMENTED`.

## 1. Platform Gateway authentication

| Field | Value |
| --- | --- |
| SOURCE_FILE | `services/api-gateway/internal/http/middleware` Auth / StripUntrustedIdentityHeaders; RBAC packages under `services/api-gateway/internal/*rbac` |
| SYMBOL | JWT parse (HS256 shared secret), identity header strip, company membership clients |
| CURRENT_STATUS | IMPLEMENTED for HTTP edge |
| TRUSTED_ISSUER | Identity-service signed user JWT; gateway strips client-supplied identity headers |
| CALLER_IDENTITY | User JWT subject / integration tokens with iss/aud where applicable |
| TENANT/COMPANY/ACTOR | From verified auth context + membership lookups; body/`X-Company-ID` not authority |
| OPERATION/OBJECT | Route/RBAC scoped |
| EXPIRATION / REPLAY / REVOCATION | JWT exp; no DB grant spend at edge |
| DATABASE_ENFORCEMENT | NO — gateway only |

## 2. Identity / membership / RBAC

| Field | Value |
| --- | --- |
| SOURCE_FILE | Identity service company membership APIs; gateway `ListUserCompanies`; service RBAC helpers |
| SYMBOL | ACTIVE membership checks |
| CURRENT_STATUS | IMPLEMENTED for application authorization |
| DATABASE_ENFORCEMENT | Repository predicates only; not a scoped-grant ledger |

## 3. Internal service authentication

| Field | Value |
| --- | --- |
| SOURCE_FILE | `packages/shared-go` internalauth / integrationauth |
| SYMBOL | Constant-time service tokens; integration iss/aud/exp/nbf/jti precedent |
| CURRENT_STATUS | IMPLEMENTED |
| DATABASE_ENFORCEMENT | NO |
| LIMIT | Service login/token alone does not prove end-user actor authority |

## 4. Document WriteAuthorityGrant.v1 (PR429 lineage)

| Field | Value |
| --- | --- |
| SOURCE_FILE | `packages/shared-go/writeauthority/*`; `services/document-service/internal/writegrant/*`; gateway/shipment issuers |
| SYMBOL | `GrantClaims`, `Issuer.Issue`, `Verifier`, `writegrant` ledger spend |
| CURRENT_STATUS | IMPLEMENTED in code paths; **runtime activation remains fail-closed without loaded keys / safe DB role** (`DOCUMENT_WRITE_AUTHORITY.md`) |
| TRUSTED_ISSUER | `bintrans/api-gateway` and `bintrans/shipment-service` public-key verification; document-service must not issue user grants |
| CALLER_IDENTITY | `sub`, `act_kind`, `act_service` |
| TENANT/COMPANY | `tenant_id`, `company_id` claims + server revalidation |
| OPERATION/OBJECT | Operation enum + resource_type/id + resource_binding pins |
| EXPIRATION | `iat`/`exp` (short TTL) |
| REPLAY_PREVENTION | `documents.write_grant_spent.jti` insert in same txn as business write (`000106`) |
| REVOCATION | Membership/resource revalidation; purge functions for expired rows |
| DATABASE_ENFORCEMENT | PARTIAL — spend ledger + RLS on ledger tables for `document_runtime`; business tables still rely on app path |

## 5. Grant spend and create idempotency storage

| Field | Value |
| --- | --- |
| SOURCE_FILE | `infrastructure/migrations/000106_write_grant_spent.up.sql`, `000107_document_create_idempotency.up.sql` |
| SYMBOL | `documents.write_grant_spent`, `documents.document_create_idempotency`, purge SECURITY DEFINER functions |
| CURRENT_STATUS | IMPLEMENTED schema; used by document writegrant ledger |
| DATABASE_ENFORCEMENT | YES for ledger tables (INSERT/SELECT only to `document_runtime`, tenant RLS) |

## 6. GRANT-018 / GRANT-019 / GRANT-020

| ID | STATUS | Evidence |
| --- | --- | --- |
| GRANT-018 | OPEN / NOT CLAIMED | Needs later HTTP POD flow (`docs/.../b1/DOCUMENT_WRITE_AUTHORITY.md`; `grant_matrix_test.go` comment) |
| GRANT-019 | PARTIAL local effects only | Denied request produces no document/version/file/attachment/ledger/idempotency/POD/object writes; finance/CT effects not claimed |
| GRANT-020 | OPEN / NOT CLAIMED | Needs live shipment authority change / TOCTOU authz-resource change proof |

## 7. Database roles (foundation)

| Role | SOURCE | STATUS | Notes |
| --- | --- | --- | --- |
| `freight_migrations` | `000105` family | IMPLEMENTED NOLOGIN owner | Migration/function owner |
| `shipment_runtime` | `000105` | IMPLEMENTED NOLOGIN | Broad transport/documents SELECT/DML grants; not actor proof |
| `document_runtime` | `000106` | IMPLEMENTED NOLOGIN | Ledger INSERT/SELECT only; SET LOCAL ROLE in writegrant path |
| `company_runtime` | `000105` | IMPLEMENTED NOLOGIN | Company activation surface |
| Shared `freight` login | ops/runtime | IMPLEMENTED LOGIN residual | Still used as shared pool principal in places; outbox/billing docs treat this as HIGH residual |
| `billing_runtime` / outbox worker | B1A docs | DOC_ONLY | Not created on this baseline |

## 8. POD completed-delivery evidence authority (`000108`)

| Field | Value |
| --- | --- |
| SOURCE_FILE | `infrastructure/migrations/000108_*.sql`; `services/shipment-service/internal/podauthority/evidence_reader.go` |
| SYMBOL | `transport.pod_completed_delivery_evidence_exists`; `CommandEvidenceAuthority` |
| CURRENT_STATUS | IMPLEMENTED function; financial protected flag remains fail-closed in product wiring |
| TRUSTED_ISSUER | N/A (evidence pins + locks) |
| DATABASE_ENFORCEMENT | YES for evidence boolean via SECURITY DEFINER; EXECUTE only `shipment_runtime`; PUBLIC revoked |
| LIMIT | Does not authorize Billing EXECUTE; xmax same-txn lock assertion; compromised UPDATE principal residual documented historically |

## 9. Session GUC usage

| Field | Value |
| --- | --- |
| SOURCE_FILE | Document writegrant `set_config('app.tenant_id', ..., true)` with `SET LOCAL ROLE document_runtime` |
| CURRENT_STATUS | IMPLEMENTED for ledger RLS |
| AUTHORITY STATUS | **Not accepted as authority for cross-service protected SQL** (`CALLER_SETTABLE_GUC_AS_AUTHORITY_ACCEPTED=NO`). B1A explicitly rejects GUC as tenant authority |

## 10. What is missing for a shared DB authority

- No shared grant table covering Shipment Decision Writer, Billing cross-schema reads, Billing protected writes, and Outbox system worker with one schema.
- No dedicated Billing/Shipment LOGINs on main.
- No database deny of Decision Writer direct INSERT (C-001..C-004 still DOC_ONLY).
- Argument-checked SECURITY DEFINER proposals still leave `ARGUMENT_IDENTITY_RESIDUAL` open.
