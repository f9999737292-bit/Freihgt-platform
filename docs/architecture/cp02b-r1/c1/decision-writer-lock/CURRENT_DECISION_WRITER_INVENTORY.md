# Current decision writer inventory

Baseline: `329a617ee2531c7312835ca2ed2d19efeee6ae14`. Facts below are from that tree. Absent writers are recorded as absent.

## Decision table

`transport.transport_execution_pod_requirement_decisions` is created by `infrastructure/migrations/000098_tms_pod_requirement_decision_foundation_v0_4d.up.sql`.

| Item | Fact | Reference |
| --- | --- | --- |
| Primary key | `id uuid` | `000098` lines 5–6 |
| Version identity | `UNIQUE (operating_tenant_id, execution_action_id, decision_version)` and `decision_version >= 1` | lines 49–52 |
| Latest-row index | `(operating_tenant_id, execution_action_id, decision_version DESC)` | lines 96–97 |
| Execution FK | `(execution_id, operating_tenant_id)` → `transport.transport_executions (id, operating_tenant_id)` | lines 28–30 |
| Action FK | `execution_action_id` → `transport.transport_execution_actions (id)` | lines 31–33 |
| Stop FK | `execution_stop_id` → `transport.transport_execution_stops (id)` | lines 34–36 |
| Revision FK | `execution_revision_id` → `transport.transport_execution_revisions (id)`, nullable | lines 12, 37–39 |
| Shipment FK | `shipment_id` → `transport.shipments (id)` | lines 40–42 |
| Cargo FK | `cargo_id` → `transport.cargoes (id)` | lines 43–45 |
| Supersedes FK | `supersedes_decision_id` → the same table, nullable, not equal to `id` | lines 46–54 |
| State check | `UNKNOWN` with null requirement fields, or `KNOWN` true with document type `POD`, or `KNOWN` false with null document type | lines 59–93 |
| RLS | none on this table | `000098` has no `ENABLE ROW LEVEL SECURITY` |
| Header | migration does not write known decisions and does not backfill | lines 1–3 |

`KNOWN` requires `execution_revision_id`, `source_policy_id`, `source_policy_version`, `requirement_decided_at`, and `decision_actor_class = 'SYSTEM'`. `UNKNOWN` requires `execution_revision_id` to be unconstrained by that branch and requires `pod_required` to be null.

## Triggers and functions on the decision table

| Object | Behavior | Reference |
| --- | --- | --- |
| `transport.reject_pod_requirement_decision_mutation()` | raises `POD_REQUIREMENT_DECISION_IMMUTABLE` / `23514` | `000098` lines 99–107 |
| `trg_pod_requirement_decisions_no_update` | `BEFORE UPDATE` for each row | lines 109–112 |
| `trg_pod_requirement_decisions_no_delete` | `BEFORE DELETE` for each row | lines 114–117 |
| `transport.validate_pod_requirement_decision_insert()` | `BEFORE INSERT` validation, no row lock | lines 119–185 |
| `trg_pod_requirement_decisions_insert` | `BEFORE INSERT` for each row | lines 187–190 |

The insert function is `LANGUAGE plpgsql` and is not `SECURITY DEFINER`. It is not `ENABLE ALWAYS`. A session that is allowed to set `session_replication_role` to `replica`, or a table owner that disables the trigger, skips it. Privilege consequences are in `DECISION_WRITER_PRIVILEGE_AND_BYPASS_MODEL.md`.

Insert checks that do exist:

- Action `action_type` is `DELIVERY`, and stop, shipment, and cargo match the new row. Mismatch raises `POD_REQUIREMENT_SUBJECT_MISMATCH`.
- Stop `execution_id` and `operating_tenant_id` match the new row.
- Non-null revision belongs to the same execution and operating tenant. Mismatch raises `POD_REQUIREMENT_REVISION_MISMATCH`.
- Non-null `supersedes_decision_id` is the same tenant and action, and its `decision_version` is strictly less than the new version. Failure raises `POD_REQUIREMENT_SUPERSEDES_INVALID`.

Insert checks that do not exist:

- No lock of the action, revision, execution, or stop.
- No requirement that the revision is `ACTIVE`.
- No requirement that `decision_version = max(decision_version) + 1`.
- No requirement that `supersedes_decision_id` is present.
- No comparison against `transport.transport_execution_active_shipments` or `transport.transport_execution_participants`.
- No read of `documents.pod_delivery_action_evidence`.

## Classification

| Field | Value |
| --- | --- |
| `DECISION_PRODUCT_WRITER_EXISTS` | `NO` |
| `DECISION_INSERT_ENTRY_POINTS` | SQL `INSERT` by a role that has `INSERT`. Product Go has none. Integration tests listed below |
| `DECISION_UPDATE_ALLOWED` | `NO` for sessions that cannot disable `trg_pod_requirement_decisions_no_update` |
| `DECISION_DELETE_ALLOWED` | `NO` for sessions that cannot disable `trg_pod_requirement_decisions_no_delete` |
| `DECISION_APPEND_ONLY_CONTRACT` | `YES` under those triggers. Append is a new row, not an update |
| `DECISION_VERSION_GENERATION` | Caller-supplied integer. Uniqueness is `(operating_tenant_id, execution_action_id, decision_version)`. No sequence |
| `DECISION_CURRENT_SELECTION_RULE` | `ORDER BY decision_version DESC LIMIT 1` for one operating tenant and action |
| `ACTION_IDENTITY_OWNER` | shipment-service writes `transport.transport_execution_actions`. Row identity is `id` |
| `EXECUTION_REVISION_OWNER` | shipment-service writes `transport.transport_execution_revisions` and `transport.transport_executions.current_revision_id` |

## Readers on main

| Symbol | Lock | Statement | Reference |
| --- | --- | --- | --- |
| `PODRequirementRepository.loadLatestDecision` | none | latest version by tenant and action | `services/shipment-service/internal/repository/pod_requirement_repository.go` lines 65–76 |
| `loadLatestPODRequirement` | none | same ordering, narrower column list | `services/shipment-service/internal/repository/delivery_pod_guard.go` lines 66–76 |
| `rejectDeliveryWithoutPOD` | none of its own | called after command locks | `delivery_pod_guard.go` lines 28–29; call at `transport_execution_command_repository.go` line 540 |
| `rejectFinancialStatusWithoutPOD` | execution `FOR UPDATE` earlier in the same function | decision read at line 89 | `financial_pod_guard.go` lines 69–89 |
| `transport.pod_completed_delivery_evidence_exists` | requires execution `xmax` of the current transaction | does not read the decision table | `000108` lines 11–30 |

`PODRequirementRepository` documents the missing-row behavior: it does not insert. `pod_requirement_repository.go` lines 14–16.

Billing-register-service has no reference to `pod_requirement_decisions`.

## Writers found

Product Go: no `INSERT INTO transport.transport_execution_pod_requirement_decisions`.

SQL functions and migrations: `000098` creates the table and does not insert a decision row. Later migrations do not insert one. `000105` grants `shipment_runtime` `SELECT` only.

Integration tests that insert directly:

- `services/shipment-service/internal/integration/transportexecution/pod_requirement_foundation_integration_test.go` line 592
- `services/shipment-service/internal/integration/transportexecution/pod_lifecycle_integration_test.go` line 333
- `services/document-service/internal/integration/podaction/matrix_test.go` lines 441 and 462

The foundation test also expects `UPDATE` to fail with `POD_REQUIREMENT_DECISION_IMMUTABLE` (`pod_requirement_foundation_integration_test.go` line 93).

Seed fixtures and administrative HTTP handlers that insert a decision: none found.

`document_runtime` is created in `000106` as `NOLOGIN NOSUPERUSER NOBYPASSRLS` and is not granted the decision table.

## Parent tables the lock must name

| Table | Authoritative fields | Owner | Existing lock on the decision path |
| --- | --- | --- | --- |
| `transport.transport_executions` | `id`, `operating_tenant_id`, `current_revision_id` | shipment-service. `000103` lines 1225 grants `shipment_runtime` `SELECT, INSERT, UPDATE` | Command `Execute` `FOR UPDATE` at `transport_execution_command_repository.go` lines 75–80. Financial guard `lockFinancialExecutions` `FOR UPDATE` at `financial_pod_guard.go` lines 198–203. Successor `FOR UPDATE` at `transport_execution_successor_repository.go` lines 85–90. Disposition `lockExecution` `FOR UPDATE` at `transport_execution_disposition_repository.go` lines 487–494 |
| `transport.transport_execution_revisions` | `id`, `execution_id`, `operating_tenant_id`, `status` | shipment-service. `000103` lines 1226–1243 grant `SELECT, INSERT` and column `UPDATE`, and revoke `DELETE` | Successor updates `status` without a prior `SELECT FOR` lock, `transport_execution_successor_repository.go` lines 151–156. Command reads `ACTIVE` without `FOR SHARE`, `transport_execution_command_repository.go` lines 91–95 |
| `transport.transport_execution_actions` | `id`, `action_type`, `execution_stop_id`, `shipment_id`, `shipment_tenant_id`, `cargo_id`, `status` | shipment-service. `000104` line 21 grants `SELECT, INSERT, UPDATE` | `loadAction` `FOR UPDATE` at `transport_execution_command_repository.go` lines 876–883. The decision insert trigger does not lock it |
| `transport.transport_execution_stops` | `id`, `execution_id`, `operating_tenant_id` | shipment-service. `000104` line 19 | `loadStop` `FOR UPDATE OF stop` at lines 857–866. Not locked by the decision trigger |
| `transport.transport_execution_active_shipments` | one active slot per `(shipment_tenant_id, shipment_id)` | shipment-service. Created in `000088` lines 76–80 | Financial binding reads it. Decision insert does not |
| `transport.transport_execution_participants` | historical `(execution_id, shipment_tenant_id, shipment_id, cargo_id)` | shipment-service. `000088` lines 58–68 | Financial binding reads it. Decision insert does not |

`transport_execution_revisions_one_active_idx` is a partial unique index on `execution_id WHERE status = 'ACTIVE'` (`000088` lines 48–50). PostgreSQL 13.3 says the columns that upgrade an `UPDATE` to `FOR UPDATE` are those in a unique index usable by a foreign key, and that partial indexes are not in that set. A status change from `ACTIVE` to `SUPERSEDED` therefore takes `FOR NO KEY UPDATE` under the current rule. The manual says that column set may change later. The reader lock stays `FOR SHARE`, which conflicts with both `FOR NO KEY UPDATE` and `FOR UPDATE`.

## Evidence table beside the decision

`000099` creates `documents.pod_delivery_action_upload_intent` and `documents.pod_delivery_action_evidence`. Evidence identity updates raise `POD_ACTION_EVIDENCE_IMMUTABLE` (`000099` lines 115–128). Intent pin columns are rejected by `trg_pod_delivery_action_intent_pin`. Document-service does not read or write the decision table. `000108` reads evidence only after the caller has locked the execution in the same transaction. It does not insert a decision.

## Current action lock protocol

`CURRENT_ACTION_LOCK_PROTOCOL=NONE_ON_DECISION_INSERT`.

Command confirm holds the execution `FOR UPDATE` and the action `FOR UPDATE` before `rejectDeliveryWithoutPOD`. Financial status holds the execution `FOR UPDATE` before `loadLatestPODRequirement` and does not lock the action. Neither path is a database rule on `INSERT`. A session that can `INSERT` while those `FOR UPDATE` locks are absent does not have to lock the action.
