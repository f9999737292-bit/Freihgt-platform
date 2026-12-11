# Billing acceptance specifications B1-036..050 (PROPOSED_NOT_RUN)

Draft for later publication in Billing B1A module (separate task; **do not edit PR435**).  
Aligns with AUTH-001..035 and published B1-001..035 (`NOT_RUN` at PR435 `229e75e8`).

All scenarios below: **PROPOSED_NOT_RUN**.

| ID | Scenario | Aligns |
| --- | --- | --- |
| B1-036 | Forged tenant denied on each Q-XS function and protected billing writes | AUTH-001 |
| B1-037 | Forged actor denied | AUTH-003 |
| B1-038 | Direct SQL by billing_runtime without valid grant denied, including hand-written cross-schema SELECT | AUTH-013 |
| B1-039 | Function owner is billing authority NOLOGIN; PUBLIC EXECUTE absent; freight_migrations not owner | AUTH-034 |
| B1-040 | billing_runtime cannot insert, expand, retarget, or un-revoke grant | AUTH-010..012 |
| B1-041 | Wrong audience (document-service, shipment runtime) denied | AUTH-004/030/033 |
| B1-042 | Wrong operation or object denied (incl. wrong action / wrong Q-XS family) | AUTH-005/006 |
| B1-043 | Outbox worker cannot update tenant_id/payload; cannot run Q-XS/financial; cannot impersonate user | AUTH-023/032 |
| B1-044 | Connection reuse carries no tenant/actor/grant in session | AUTH-018 |
| B1-045 | Concurrent revocation/expiry after billing lock wait denies financial effect with no partial write | AUTH-021/022/028 |
| B1-046 | Buyer vs carrier tenant/company mismatch denied on Q-XS-01 and Q-XS-03 | G-SDA-MED-001 |
| B1-047 | No EXECUTE on `transport.pod_completed_delivery_evidence_exists` by billing or outbox login | AUTH-C009 |
| B1-048 | Unknown commit outcome with same settlement idempotency key returns one settlement; no broader grant mint | AUTH-035 |
| B1-049 | SAVEPOINT rollback leaves neither spent grant nor financial row | AUTH-029 |
| B1-050 | Shared freight login as billing credential denied | AUTH-019 |

## Publication note

Publish into Billing module acceptance matrix via separate Controller task. Until then this file is the Shared Authorization draft only.
