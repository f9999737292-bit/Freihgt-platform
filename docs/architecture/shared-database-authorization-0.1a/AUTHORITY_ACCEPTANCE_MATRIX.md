# Authority acceptance matrix (future)

All scenarios are **acceptance specifications only**. Not executed. `LOCAL_PROOFS_RUN=NO`. Disposable environment only if separately coordinated (Agent H owns local Docker).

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

## Coverage mapping (design)

| Area | IDs |
| --- | --- |
| Forgery / binding | 001–006 |
| Lifecycle | 007–008, 021–022 |
| Issuer / consumer ACL | 009–012 |
| Direct SQL / enumeration | 013–014 |
| Concurrency / txn / pool | 015–018 |
| Identity isolation | 019, 023 |
| Positive / compat / finance | 020, 024, 025 |
