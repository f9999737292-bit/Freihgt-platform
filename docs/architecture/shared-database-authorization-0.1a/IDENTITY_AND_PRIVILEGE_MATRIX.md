# Dedicated identity and privilege matrix (R3)

**DOCS ONLY.** No roles or credentials created. No `CREATE ROLE` / `GRANT` / `REVOKE` executed.
`IMPLEMENTATION_AUTHORIZED=NO`. Remediation: C-SDA-LOW-001, G-SDA-MED-003, **C-SDA-MED-006**.

Repository-supported Postgres family for this contract: **PostgreSQL 16** (stand/platform images).

**Official source (Controller external verification PASS, 2026-12-10):**
https://www.postgresql.org/docs/16/sql-select.html — section **Description**:
You must have `SELECT` privilege on each column used in a `SELECT` command. The use of `FOR NO KEY UPDATE`, `FOR UPDATE`, `FOR SHARE` or `FOR KEY SHARE` requires `UPDATE` privilege as well (for at least one column of each table so selected).

**C-SDA-MED-006 design requirement:** **CONFIRMED** by that official text.
**Actual privilege implementation:** **UNVERIFIED** (no GRANT/REVOKE in this stage; AUTH-043..048 remain NOT_RUN).
Minimum column UPDATE for locks does **not** claim to prevent every possible unintended write by a SECURITY DEFINER function owner — owner SQL remains an implementation gate. Future privilege matrix must account for **inherited privileges and role membership**.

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

## Row-lock privilege contract (C-SDA-MED-006)

| Statement | SELECT privilege | UPDATE privilege |
| --- | --- | --- |
| `SELECT … FOR UPDATE` | Required on each referenced column | Required on **≥1 column** of each locked table |
| `SELECT … FOR NO KEY UPDATE` | Same | Same (≥1 column) |
| `SELECT … FOR SHARE` | Same | Same (≥1 column) |
| `SELECT … FOR KEY SHARE` | Same | Same (≥1 column) |

### Design constraints

| Rule | Value |
| --- | --- |
| Broad table `UPDATE` to runtime LOGIN | **FORBIDDEN** |
| Minimum column UPDATE for locks | Prefer a dedicated non-business lock sentinel column **or** the narrowest existing column justified at implementation review — **not** full-row business UPDATE authority |
| Technical row-lock privilege ≠ user-level write authority | YES — lock capability must not be treated as authorization to mutate financial/decision business fields |
| Who holds lock SQL | **NOLOGIN SECURITY DEFINER function owner** body — not Billing/Shipment runtime LOGIN issuing cross-schema DML |
| Runtime LOGIN | **EXECUTE** on approved entrypoints only (Billing EXECUTE-only profile preserved) |
| Direct cross-schema DML from Billing runtime | **DENIED** |
| Migration administrator | May grant narrow column privileges to NOLOGIN owners during controlled DDL windows only |
| Function execution boundary | `SECURITY DEFINER`; `PUBLIC EXECUTE` revoked; runtime not member of owner role |

### Identity × privilege placement

| Actor | Row-lock SELECT+min UPDATE on domain tables | Business DML on protected tables | Notes |
| --- | --- | --- | --- |
| NOLOGIN Decision Writer owner | YES (as required by writer SQL) | Only via function body for approved effects | Runtime LOGIN has no direct lock DML |
| NOLOGIN Billing Authority owner | YES inside Billing functions for register/items/domain locks | Financial mutation only inside approved functions | Runtime LOGIN: EXECUTE only |
| Shipment / Billing runtime LOGIN | Direct lock DML **DENIED** on cross-schema / protected writers | Direct protected DML **DENIED** | May hold SELECT on own service tables only if separately justified |
| Outbox LOGIN | Claim/status/lease tables only | No Q-XS / financial / decision writer | Separate process + credential |
| Migration admin | DDL/GRANT windows | Not day-to-day owner | Handoff to NOLOGIN owners |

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
- Direct `SELECT … FOR UPDATE` (etc.) on Decision Writer protected tables

Allowed (minimum intent): `CONNECT`; `EXECUTE` on the single Decision Writer entrypoint when authorized; least-privilege reads on shipment-owned tables **only as justified** by non-writer paths — **not** via decision-table DML.

## Restricted POD / Decision Writer NOLOGIN owner — minimum rights (design)

Owner of the writer function. Runtime LOGIN is **not** a member of this role.

| Object | Privileges | Justification |
| --- | --- | --- |
| Writer function | OWNER / REPLACE | Entrypoint body |
| Marker table | INSERT (function only); SELECT as needed for conflict | Marker before action lock |
| `transport_executions` | SELECT + UPDATE on ≥1 lock column (C-SDA-MED-006) | Authority segment locks; **no** broad business UPDATE |
| `transport_execution_revisions` | SELECT + UPDATE on ≥1 lock column | FOR SHARE |
| `transport_execution_actions` | SELECT + UPDATE on ≥1 lock column | FOR NO KEY UPDATE; **no** unsolicited business field UPDATE |
| Decision table | INSERT (via function only) | Protected effect |
| Grant spend / grant catalog tables | SELECT + INSERT spend as designed | Consumption inside function |
| Sequences for decision id | USAGE/SELECT if serial/identity used | Only if required by INSERT |
| Parent FK tables | No blanket INSERT/UPDATE | Verify SELECT (+ lock column UPDATE if locking parents) at implementation |

## Restricted Billing Authority NOLOGIN owner — minimum rights (design)

| Object | Privileges |
| --- | --- |
| Per Q-XS / write family functions | OWNER |
| Cross-schema tables locked in Alternative A / known-register path | SELECT + UPDATE on ≥1 lock column **inside function only** |
| Billing register / items (owned schema) | SELECT + lock-column UPDATE + mutation rights **only as required by approved financial ops** |
| Grant validate/spend objects | SELECT/INSERT as designed inside functions |
| PUBLIC | EXECUTE revoked |

Billing runtime: **EXECUTE** on approved functions only; **deny** table/column SELECT/DML on transport/rfx/documents/core; **deny** EXECUTE on `transport.pod_completed_delivery_evidence_exists` (000108).

## Trusted issuer

INSERT grants; set revoke flag; no unrestricted business DML; highest credential isolation.

## Migration administrator

DDL in controlled windows; creates NOLOGIN owners; grants narrow lock-column UPDATE to owners; **must not remain** the owner identity for day-to-day restricted functions after handoff.

## PARENT_LOCK_PRIVILEGES_JUSTIFIED

Yes at design level under C-SDA-MED-006: locking clauses need SELECT + ≥1-column UPDATE; INSERT/UPDATE on parent business columns **not** granted by default — each must be justified by concrete SQL at implementation and reviewed again.

## Future privilege acceptance specifications (PROPOSED_NOT_RUN)

New IDs (do not reuse AUTH-001..042 / B1-001..050):

| ID | Scenario | Expected |
| --- | --- | --- |
| AUTH-043 | Billing runtime LOGIN lacks table UPDATE on transport/register lock targets | Lock SQL as runtime fails / denied |
| AUTH-044 | Billing Authority NOLOGIN owner can `FOR UPDATE` register with only narrow column UPDATE | Lock succeeds inside function |
| AUTH-045 | Shipment runtime LOGIN cannot `FOR UPDATE` decision/execution tables directly | Deny |
| AUTH-046 | Decision Writer owner has SELECT + ≥1-column UPDATE sufficient for authority-segment locks; no broad UPDATE | Lock OK; unauthorized business UPDATE denied |
| AUTH-047 | Billing runtime cannot direct cross-schema DML even if EXECUTE granted on unrelated functions | Deny |
| AUTH-048 | PUBLIC EXECUTE absent on restricted writers; freight_migrations not runtime owner | Probe PASS |

All **PROPOSED_NOT_RUN**. No PASS marks.
