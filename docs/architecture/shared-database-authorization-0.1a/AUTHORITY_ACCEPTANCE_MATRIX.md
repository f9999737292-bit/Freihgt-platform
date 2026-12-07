# Authority acceptance matrix (future)

All scenarios are **acceptance specifications only**. Not executed. `ACCEPTANCE_MATRIX_TESTS_EXECUTED=NO`. Disposable environment only if separately coordinated (Agent H owns local Docker).

**ACCEPTANCE_MATRIX_TOTAL=35** unique scenarios (AUTH-001..AUTH-035).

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

## Coverage mapping (design)

| Area | IDs |
| --- | --- |
| Forgery / binding | 001–006, 030 |
| Lifecycle | 007–008, 021–022, 028 |
| Issuer / consumer ACL | 009–012, 026–027 |
| Direct SQL / enumeration | 013–014 |
| Concurrency / txn / pool / SAVEPOINT | 015–018, 029, 035 |
| Identity isolation | 019, 023, 032, 034 |
| Positive / compat / finance / non-expansion | 020, 024–025, 031, 033 |
