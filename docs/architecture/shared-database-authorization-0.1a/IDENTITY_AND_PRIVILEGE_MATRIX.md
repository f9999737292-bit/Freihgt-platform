# Dedicated identity and privilege matrix (R2)

**DOCS ONLY.** No roles or credentials created.  
`IMPLEMENTATION_AUTHORIZED=NO`. Remediation: C-SDA-LOW-001, G-SDA-MED-003, C-004 privilege clarity.

## Identity summary

| Identity | LOGIN | Role |
| --- | --- | --- |
| Shipment runtime | LOGIN | Consumer of Decision Writer EXECUTE only |
| Billing runtime | LOGIN | EXECUTE approved family functions only; Billing-owned table min rights |
| Billing outbox worker | LOGIN | Claim/status/lease only; separate process |
| Document runtime | LOGIN | Document profile only |
| Trusted grant issuer | LOGIN / controlled path | Mint/revoke grants |
| Restricted POD / Decision Writer owner | **NOLOGIN** | Owns writer SECURITY DEFINER; **not** `freight_migrations` |
| Restricted Billing Authority owner | **NOLOGIN** | Owns Billing family functions; **not** `freight_migrations` |
| Migration administrator | LOGIN admin | DDL windows only; **not** long-term restricted-function owner |
| Cleanup worker (future) | LOGIN | Cleanup contract only; activation forbidden until accepted |

## Shipment runtime LOGIN — forbidden (explicit)

- Direct **INSERT** on protected decision table  
- Direct **UPDATE** on protected decision table  
- Direct **DELETE** on protected decision table  
- Unauthorized **TRUNCATE**  
- Unauthorized ownership changes  
- Unauthorized **SET ROLE** (issuer / owners / freight)  
- Grant mint or expansion  
- Shared freight fallback  
- SUPERUSER / BYPASSRLS / CREATE  

Allowed (minimum intent): `CONNECT`; `EXECUTE` on the single Decision Writer entrypoint when authorized; least-privilege reads on shipment-owned tables **only as justified** by non-writer paths — **not** via decision-table DML.

## Restricted POD / Decision Writer NOLOGIN owner — minimum rights (design)

Owner of the writer function. Runtime LOGIN is **not** a member of this role.

| Object | Privileges | Justification |
| --- | --- | --- |
| Writer function | OWNER / REPLACE | Entrypoint body |
| Marker table | INSERT (function only); SELECT as needed for conflict | Marker before action lock |
| `transport_executions` | SELECT (+ lock via SELECT FOR SHARE/UPDATE as used in SQL) | Authority segment; **no** business UPDATE unless existing command path owned elsewhere |
| `transport_execution_revisions` | SELECT | FOR SHARE |
| `transport_execution_actions` | SELECT | FOR NO KEY UPDATE requires SELECT; **no** column UPDATE of action business fields by writer unless contract adds it |
| Decision table | INSERT (via function only) | Protected effect |
| Grant spend / grant catalog tables | SELECT + INSERT spend as designed | Consumption inside function |
| Sequences for decision id | USAGE/SELECT if serial/identity used | Only if required by INSERT |
| Parent FK tables touched only by FK | No blanket INSERT/UPDATE | **Do not** grant INSERT/UPDATE on parents merely because FK exists; `FOR KEY SHARE` on insert is taken by Postgres for the inserting role’s rights on referenced keys — verify at implementation that SELECT on referenced PK columns suffices |

**Rule:** Distinguish privileges for `SELECT … FOR SHARE` / `FOR NO KEY UPDATE` (need SELECT, not row UPDATE) from privileges that mutate business rows. No blanket schema-level DML.

## Restricted Billing Authority NOLOGIN owner — minimum rights (design)

| Object | Privileges |
| --- | --- |
| Per Q-XS / write family functions | OWNER |
| Cross-schema tables | **None** to runtime; function body uses definer rights narrowly |
| Grant validate/spend objects | SELECT/INSERT as designed inside functions |
| PUBLIC | EXECUTE revoked |

Billing runtime: **EXECUTE** on approved functions only; **deny** table/column SELECT/DML on transport/rfx/documents/core; **deny** EXECUTE on `transport.pod_completed_delivery_evidence_exists` (000108).

## Trusted issuer

INSERT grants; set revoke flag; no unrestricted business DML; highest credential isolation.

## Migration administrator

DDL in controlled windows; creates NOLOGIN owners; **must not remain** the owner identity for day-to-day restricted functions after handoff to dedicated NOLOGIN owners.

## PARENT_LOCK_PRIVILEGES_JUSTIFIED

Yes at design level: lock modes require SELECT (and row lock capability inherent to SELECT FOR …); INSERT/UPDATE on parent tables **not** granted by default from this matrix — each must be justified by concrete SQL at implementation and reviewed again.
