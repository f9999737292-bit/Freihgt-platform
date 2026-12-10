# Authority acceptance matrix (future)

All scenarios are **acceptance specifications only**. Not executed. `ACCEPTANCE_MATRIX_TESTS_EXECUTED=NO`. Disposable environment only if separately coordinated (Agent H owns local Docker).

**ACCEPTANCE_MATRIX_TOTAL=48** unique scenarios (AUTH-001..035; AUTH-036..042 R2; AUTH-043..048 R3).
AUTH-001..035 unchanged (specs only). AUTH-036..048 and PG-R3-01..06 are **PROPOSED_NOT_RUN**. No PASS marks. AUTH-029/040 remain NOT_RUN.

| ID | Scenario | Expected |
| --- | --- | --- |
| AUTH-001 | Forged tenant rejected | Deny |
| AUTH-002 | Forged company rejected | Deny |
| AUTH-003 | Forged actor rejected | Deny |
| AUTH-004 | Wrong service audience rejected | Deny |
| AUTH-005 | Wrong operation rejected | Deny |
| AUTH-006 | Wrong object rejected | Deny |
| AUTH-007 | Expired grant rejected | Deny |
| AUTH-008 | Revoked grant rejected | Deny |
| AUTH-009 | Unauthorized issuer rejected | Deny |
| AUTH-010 | Runtime cannot mint grant | Deny |
| AUTH-011 | Runtime cannot expand grant | Deny |
| AUTH-012 | Runtime cannot reset consumption | Deny |
| AUTH-013 | Direct SQL without valid grant rejected | Deny |
| AUTH-014 | Cross-tenant object enumeration rejected | Deny |
| AUTH-015 | Duplicate consumption safe | Second fails; first consistent |
| AUTH-016 | Rollback semantics verified | Spend rolls back with txn |
| AUTH-017 | Concurrent consumption safe | Exactly one winner |
| AUTH-018 | Connection pool reuse safe | No ambient authority leak |
| AUTH-019 | Shared credential fallback denied | Deny |
| AUTH-020 | Legitimate scoped operation succeeds | Allow |
| AUTH-021 | Grant revocation concurrency | Pending op sees revoke post-lock |
| AUTH-022 | Expiry after lock wait | Reject if expired post-lock |
| AUTH-023 | System worker restricted scope | No arbitrary user ops |
| AUTH-024 | Existing document grant compatibility | Document profile still works; no silent expand |
| AUTH-025 | No unauthorized financial effect | Deny / zero financial side effect |
| AUTH-026 | Trusted issuer cannot authorize forged membership | Deny without authoritative membership |
| AUTH-027 | Runtime consumer cannot impersonate trusted issuer | Deny |
| AUTH-028 | Grant revocation during lock wait | Reject post-lock if revoked |
| AUTH-029 | SAVEPOINT rollback cannot preserve unauthorized protected effect | No retained unauthorized effect |
| AUTH-030 | Grant cannot cross service audience | Deny (complements AUTH-004) |
| AUTH-031 | Idempotent replay cannot authorize another operation | Deny cross-operation replay |
| AUTH-032 | Outbox authority cannot impersonate arbitrary actor | Deny |
| AUTH-033 | Document grant cannot authorize Billing or Shipment operation | Deny |
| AUTH-034 | Migration owner privileges are excluded from runtime identities | Deny / absent from runtime |
| AUTH-035 | Unknown transaction outcome does not permit duplicate financial effect | Idempotent safe; no double effect |
| AUTH-036 | Grant expires during domain lock wait | Deny at post-lock `clock_timestamp()` check |
| AUTH-037 | Grant expires during grant lock wait | Deny |
| AUTH-038 | Alternative A unified order: natural-key resolve/create → unique-wait before execution → register FOR UPDATE → tenant/company match → lifecycle (DRAFT\|CALCULATED for add-item) → item locks → authority segment → grant validate/consume → mutation → commit; deny rolls back new register; no ON CONFLICT DO NOTHING as wait elimination; 40P01 whole-txn retry is recovery only | Deny unsafe paths; no orphan register; no item on company/lifecycle mismatch |
| AUTH-039 | Evidence lock before grant on combined revocation | No grant→evidence inversion |
| AUTH-040 | SAVEPOINT cannot leave spent grant without decision (and reverse) | Bidirectional residue forbidden |
| AUTH-041 | Marker inserted before action lock; second same-txn writer denied | C-DWL-031 class |
| AUTH-042 | Cleanup cannot delete grant/spend needed for in-flight auth or retention | Cleanup inactive until contract accepted |
| AUTH-043 | Billing runtime LOGIN lacks table UPDATE on transport/register lock targets | Lock-as-runtime denied |
| AUTH-044 | Billing Authority NOLOGIN owner locks register with narrow column UPDATE only | Lock OK inside function |
| AUTH-045 | Shipment runtime LOGIN cannot FOR UPDATE decision/execution tables directly | Deny |
| AUTH-046 | Decision Writer owner: SELECT + ≥1-column UPDATE for locks; no broad UPDATE | Lock OK; business UPDATE denied |
| AUTH-047 | Billing runtime cannot direct cross-schema DML | Deny |
| AUTH-048 | PUBLIC EXECUTE absent; freight_migrations not runtime owner | Probe PASS |

## PostgreSQL proof proposals PG-R3-01..06 (Agent G scenarios; PROPOSED_NOT_RUN)

No database execution. No containers. Deterministic session barriers required at implementation.

| ID | Scenario | Lock modes | Barriers | Expected SQLSTATE / outcome | Post-txn assertions |
| --- | --- | --- | --- | --- | --- |
| PG-R3-01 | Reproduce former conflicting order (execution held, then unique wait on register) vs close holding register | T1: exec FOR SHARE/UPDATE then INSERT conflict; T2: register FOR UPDATE | Barrier after T1 exec lock before T1 insert; T2 acquires register first | Deadlock `40P01` and/or extended wait; documents unsafe former path | Cleanup both txns; no durable orphan |
| PG-R3-02 | Corrected Alternative A register-first with coordinated concurrent txns | Both: register resolve/lock before exec | Barrier after each register lock before exec | Both complete without include↔close cycle from unique wait under exec | At most consistent register+items per rules |
| PG-R3-03 | Concurrent natural-key inserts `(tenant_id, register_number)` | Two INSERT racers | Simultaneous commit attempt | One winner; loser waits then unique violation or sees row — **one** register | `COUNT(*)=1` for key |
| PG-R3-04 | Company mismatch after register FOR UPDATE | Register FOR UPDATE then company check | After lock before item insert | Deny; no item; no grant spend | Register unchanged parties; zero new items |
| PG-R3-05 | Authority failure after new register INSERT | INSERT register then deny | After INSERT before commit | Full ROLLBACK | Zero register row for that attempt |
| PG-R3-06 | `ON CONFLICT DO NOTHING` can still wait after execution acquisition | Exec lock then ON CONFLICT insert | T2 holds conflicting register/xact | Wait observed after exec held — proves ON CONFLICT ≠ wait elimination | Bounded timeout; rollback; cleanup |

**Timeouts:** bounded statement/lock timeouts per harness (design: fail closed, no hang).
**Cleanup:** ROLLBACK all sessions; delete synthetic tenant fixtures only in disposable DB.
All six remain **PROPOSED_NOT_RUN**.

## Coverage mapping (design)

| Area | IDs |
| --- | --- |
| Forgery / binding | 001–006, 030 |
| Lifecycle | 007–008, 021–022, 028, 036–037 |
| Issuer / consumer ACL | 009–012, 026–027 |
| Direct SQL / enumeration | 013–014 |
| Concurrency / txn / pool / SAVEPOINT / register | 015–018, 029, 035, 038–041; PG-R3-01..06 |
| Identity / privileges | 019, 023, 032, 034, 043–048 |
| Positive / compat / finance / non-expansion / cleanup | 020, 024–025, 031, 033, 042 |
