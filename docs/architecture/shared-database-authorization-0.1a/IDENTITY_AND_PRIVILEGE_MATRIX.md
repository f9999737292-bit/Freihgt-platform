# Dedicated identity and privilege matrix (future)

**DOCS ONLY.** No roles or credentials are created in this stage.  
Controller gate: `AUTH-C005`. Remediation: **C-SDA-LOW-001**, **G-SDA-MED-003**.  
`IMPLEMENTATION_AUTHORIZED=NO`.

| Identity | LOGIN | Minimum privileges | Forbidden | Credential | Pool | Process |
| --- | --- | --- | --- | --- | --- | --- |
| Shipment runtime login | LOGIN | CONNECT; EXECUTE on Decision Writer entrypoints only when authorized; least-privilege table rights on shipment-owned objects | SUPERUSER; BYPASSRLS; grant mint/expand; SET ROLE to issuer/owners; shared freight fallback | Dedicated | Shipment pool only | Shipment process |
| Billing runtime login | LOGIN | CONNECT; **EXECUTE on individually approved family functions only** for protected cross-schema access; minimal privileges on **Billing-owned** tables only | Direct table/column SELECT or DML on transport/rfx/documents/core; blanket cross-schema SELECT; EXECUTE on `transport.pod_completed_delivery_evidence_exists` (000108); PUBLIC EXECUTE; grant mint; SET ROLE | Dedicated | Billing API pool | Billing API process |
| Billing outbox worker login | LOGIN | Outbox claim/status/lease only | Financial mutation; Q-XS EXECUTE; grant mint; human impersonation; shared freight | Dedicated | Outbox pool only | **Separate outbox process** (required) |
| Document runtime identity | LOGIN | Document schema + document spend ledger | Issuing grants for other services; Billing/Shipment writers | Dedicated | Document pool | Document process |
| Trusted grant issuer | LOGIN or controlled path | INSERT grants; revoke flag | Runtime consumer membership; unrestricted data DML | Highest isolation | Issuer-only | Issuer service |
| Restricted POD / Decision Writer NOLOGIN owner | **NOLOGIN** | Owns Decision Writer SECURITY DEFINER functions | LOGIN from apps; being `freight_migrations` | N/A | N/A | N/A — created in controlled migration window; **not** migration administrator |
| Restricted Billing Authority NOLOGIN owner | **NOLOGIN** | Owns Billing family authority functions | LOGIN from apps; PUBLIC EXECUTE; being `freight_migrations` | N/A | N/A | N/A — migration window create; **not** migration administrator |
| Migration administrator | LOGIN (admin) | DDL in controlled windows | Day-to-day app pools; owning restricted writers as the long-term owner identity | Break-glass | Admin only | Ops |

## Clarifications

- `freight_migrations` is **not** the proposed restricted-function owner (J-DWL-R2-MED-002 / C-008 / B1A-005).
- Wording **Migration-owned** is retired for dedicated NOLOGIN owners (**C-SDA-LOW-001**).
- Billing-owned tables may have a separate minimal privilege contract; that does **not** authorize foreign-schema table/column SELECT (**G-SDA-MED-003**).
- No universal privileged function.
- No shared freight fallback; no unauthorized SET ROLE.
