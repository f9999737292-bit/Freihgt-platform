# B1A acceptance matrix

`B1-001` .. `B1-020` are unchanged from `docs/architecture/cp02b-r1/a2g2/A2G2_0_1B1_IMPLEMENTATION_CONTRACT.md`. `B1-021` .. `B1-035` are added by this freeze.

Every row is `NOT_RUN`. No test in this list was executed against the platform schema, staging, or production. Local synthetic probes were not executed; see the section below.

| ID | Specification | Stage | Result |
| --- | --- | --- | --- |
| B1-001 | The billing session `current_user` is the dedicated login | B1C | `NOT_RUN` |
| B1-002 | That login is not a superuser | B1B | `NOT_RUN` |
| B1-003 | That login does not have `BYPASSRLS` | B1B | `NOT_RUN` |
| B1-004 | `SET ROLE freight` fails | B1B | `NOT_RUN` |
| B1-005 | `SET ROLE` to the migration owner fails | B1B | `NOT_RUN` |
| B1-006 | Direct `SELECT` on evidence, intent, execution, revision, action, and decision tables is false | B1B | `NOT_RUN` |
| B1-007 | `UPDATE`, `INSERT`, and `DELETE` on `documents.documents` and the evidence tables are false | B1B | `NOT_RUN` |
| B1-008 | `UPDATE`, `INSERT`, and `DELETE` on the transport authority tables are false | B1B | `NOT_RUN` |
| B1-009 | `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` is false | B1B | `NOT_RUN` |
| B1-010 | Flag-off settlement create, accessorial, and dispute statements succeed for an authorized actor | B1C | `NOT_RUN` |
| B1-011 | Flag-off register create, add item, include, and close succeed for an authorized actor | B1C | `NOT_RUN` |
| B1-012 | Obligation lookup succeeds, and the login cannot insert or update `billing.payment_obligations` | B1B | `NOT_RUN` |
| B1-013 | Settlement and register audit inserts succeed | B1B | `NOT_RUN` |
| B1-014 | A connection returned to the pool is still the dedicated login | B1C | `NOT_RUN` |
| B1-015 | `1234.56` at 20 percent remains `246.91` VAT and `1481.47` gross. Null VAT remains zero. Item base `1.255` remains `1.25` | B1C | `NOT_RUN` |
| B1-016 | The same figures through `CalculateItemAmounts` stay unchanged | B1C | `NOT_RUN` |
| B1-017 | The protected billing flow stays disabled. `ProductionGate(false)` does not call a definer | B1C | `NOT_RUN` |
| B1-018 | A missing dedicated credential does not fall back to the `freight` login | B1C | `NOT_RUN` |
| B1-019 | Down revokes the grants and drops the login without dropping business tables | B1B | `NOT_RUN` |
| B1-020 | Up, Down, and Up again leave the same privileges and the same schema version | B1B | `NOT_RUN` |
| B1-021 | Direct foreign-tenant shipment read is denied by the proposed boundary | B1B | `NOT_RUN` |
| B1-022 | A foreign commercial rate snapshot is denied | B1B | `NOT_RUN` |
| B1-023 | Foreign document access is denied | B1B | `NOT_RUN` |
| B1-024 | Unauthorized membership and company access is denied | B1B | `NOT_RUN` |
| B1-025 | A foreign register id does not return register detail | B1B | `NOT_RUN` |
| B1-026 | A foreign register id does not return register children or item sums | B1B | `NOT_RUN` |
| B1-027 | Outbox worker authority is isolated from the billing API login | B1B | `NOT_RUN` |
| B1-028 | The API login's unauthorized outbox claim is denied | B1B | `NOT_RUN` |
| B1-029 | The worker cannot access unrelated financial records | B1B | `NOT_RUN` |
| B1-030 | The dedicated login cannot elevate to `freight` or the migration owner | B1B | `NOT_RUN` |
| B1-031 | Connection pool identity is the dedicated login | B1C | `NOT_RUN` |
| B1-032 | Shared-credential fallback is denied | B1C | `NOT_RUN` |
| B1-033 | Restricted authority context cannot be forged through a GUC or `SET ROLE` | B1B | `NOT_RUN` |
| B1-034 | Legitimate flag-off billing operations still succeed inside the granted surface | B1C | `NOT_RUN` |
| B1-035 | Rollback preserves privilege boundaries and does not drop business tables | B1B | `NOT_RUN` |

`B1_001_035_MATRIX_DEFINED=YES`

## Local synthetic probes

`LOCAL_SYNTHETIC_PROOFS=NOT_RUN`

A disposable PostgreSQL was not opened.

- Docker Desktop is installed. The Docker engine pipe was not available, so no container was started.
- A local PostgreSQL 17 service is installed and running. `psql` to `127.0.0.1:5432` as `postgres` waited for a password. No password was supplied. That instance was not treated as disposable.
- No staging host, production host, platform migration, or existing application database was contacted.

The probes that remain specified and unexecuted, for a later disposable database only:

| Probe | Expected observation | Result |
| --- | --- | --- |
| Direct `SELECT` of another tenant's row by a role that holds column `SELECT` | The row is returned. Column privileges are not tenant isolation | `NOT_RUN` |
| Same read through a function that requires the stored tenant to equal the candidate, with no table `SELECT` | Mismatched candidate returns no row | `NOT_RUN` |
| `SET ROLE` to the function owner | Denied | `NOT_RUN` |
| `EXECUTE` as `PUBLIC` | Denied after `REVOKE ALL FROM PUBLIC` | `NOT_RUN` |
| `SET` of a custom GUC before the call | Function result unchanged, because the function does not read the GUC | `NOT_RUN` |
| Legitimate insert and read of a same-tenant synthetic billing row by the API role | Allowed on the granted columns | `NOT_RUN` |
| Worker role `SELECT` on a synthetic financial table | Denied | `NOT_RUN` |

These probes, when they are run, are not evidence that the billing-register-service repository integration tests passed. `B1-001` .. `B1-035` stay `NOT_RUN` until they are executed against the implementation under test.
