# Controller decisions C-001 through C-007

Stage `COMMERCIAL-MVP-CP02B-DECISION-WRITER-LOCK-DECISION-FREEZE-R2`. Baseline head `23abd927326a2c0c64a0af1896b992a53c07921a`. Reference main `329a617ee2531c7312835ca2ed2d19efeee6ae14`. J verdict recorded by the Controller: `PASS_ARCHITECTURE_WITH_CONTROLLER_DECISIONS`.

These decisions freeze the design. They do not authorize implementation, a migration, a role, a grant, or a runtime flag.

| ID | Decision | Effect |
| --- | --- | --- |
| C-001 | `RESTRICTED_WRITER_FUNCTION_PREFERRED` | The runtime path is one SQL function. A `BEFORE INSERT` security-invoker trigger does not deny direct `INSERT`. The existing trigger stays as the structural check for sessions that still have `INSERT` |
| C-002 | `MANDATORY_ACTIVE_REVISION_FOR_NEW_KNOWN_DECISIONS` | A new `KNOWN` row is rejected unless the named revision is `ACTIVE` after the revision lock. Historical rows are not rewritten |
| C-003 | `SERVER_ENFORCED_MAX_PLUS_ONE_AFTER_ACTION_LOCK` | The function reads `MAX(decision_version)` after `FOR NO KEY UPDATE` on the action and inserts that value plus one. The caller does not choose the stored version |
| C-004 | `DATABASE_ENFORCED_WRITER_BOUNDARY_REQUIRED` | The runtime login has `EXECUTE` and does not have `INSERT`, `UPDATE`, or `DELETE` on the decision table. A written convention is not the boundary |
| C-005 | `ENABLE_ALWAYS_CONDITIONAL_PENDING_REPLICATION_CONTRACT` | Do not mark a trigger `ENABLE ALWAYS` in the first cut. The repository has no replication publication. Superuser replica mode is outside the runtime boundary |
| C-006 | `DEDICATED_SHIPMENT_LOGIN_REQUIRED` | `shipment_runtime` is `NOLOGIN`. The shared `freight` login is not the writer identity. A later login is non-superuser, non-owner, and not a member of `freight` |
| C-007 | `EXPLICIT_EVIDENCE_REVOCATION_REQUIRED_BEFORE_B3_ACTIVATION_ACCEPTANCE` | Document status, a new document version, and a new execution revision are different events. New protected financial authorization must not start until an explicit revocation and supersession contract is implemented |

`IMPLEMENTATION_AUTHORIZED=NO`.
