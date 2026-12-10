# B1A implementation and rollback plan

B1A is this document set. B1B and B1C are specified and not started.

`NEW_MIGRATIONS_CREATED=NO`
`MIGRATION_NUMBER_RESERVED=NO`
`PRODUCT_CODE_CHANGED=NO`

Current migration head remains `000108`. E2E schema pin remains `108`. The next migration number is assigned only when a later controller task authorizes B1B. This plan does not pick that number.

## B1A — Legacy query authority freeze

| Item | Value |
| --- | --- |
| Purpose | Publish the 29-family inventory and the privilege contract for independent review |
| Exact files | `docs/architecture/cp02b-r1/a2g2/b1a/B1_CANONICAL_QUERY_FAMILY_MATRIX.md`, `B1_CROSS_SCHEMA_AUTHORITY_CONTRACT.md`, `B1_BILLING_REPOSITORY_PREDICATE_CONTRACT.md`, `B1_OUTBOX_WORKER_AUTHORITY.md`, `B1_DEDICATED_LOGIN_PRIVILEGE_MATRIX.md`, `B1_IMPLEMENTATION_AND_ROLLBACK_PLAN.md`, `B1_ACCEPTANCE_MATRIX.md` |
| Schema changes | None |
| Migration scope | None |
| Tests | None executed. `B1-001` .. `B1-035` specified |
| Agent A | No secret and no pool change |
| Agent B | No document-service change. PR #429 stays the merged ownership contract |
| Agent C | No edit to PR #432 and no writer or reader implementation |
| Deployment | Docs only, after review. No runtime activation |
| Rollback | Revert the docs commit. No privilege state changes |
| Activation blockers | This stage does not activate runtime |

## B1B — Dedicated billing role and restricted access

Not started. `B1B_IMPLEMENTATION_SCOPE_READY=YES` means the file list and the grant boundaries are specified. `READY_FOR_B1B=NO` until Agent J and the controller accept this freeze.

| Item | Value |
| --- | --- |
| Purpose | Create the logins and the restricted privileges from the matrix, and apply the predicate remediation |
| Exact files, later | One new up/down pair under `infrastructure/migrations/` with the number assigned at authorization time. Repository files: `billing_register_repository.go`, `billing_register_mutations_repository.go`, `billing_settlement_link_repository.go`, `freight_settlement_repository.go`, and the service store interface in `billing_register_service.go` if the unscoped `GetDetail` signature is removed. Cross-schema function bodies live in that same migration, owned by `freight_migrations`, and only if the controller accepts the function model |
| Schema changes | Roles `billing_runtime` and, if option A is accepted, `billing_outbox_worker`. Functions named in the cross-schema contract. Grants and revokes from the privilege matrix. No change to business table definitions. No change to `000108` |
| Migration scope | Up creates roles, functions, and grants. Down revokes grants, drops the functions created by that migration, and drops the new logins when nothing else depends on them. Down does not drop billing, transport, document, rfx, or core business tables |
| Tests | `B1-001` .. `B1-009`, `B1-012` privilege half, `B1-013` insert privilege, `B1-019`, `B1-021` .. `B1-030`, `B1-033`, `B1-035`, plus the repository denial tests `B1-025` and `B1-026` against the disposable database. Not GRANT-018 |
| Agent A | Coordinate the later secret name only. Do not put the secret in the migration. GRANT-018 stays Agent A and is not this migration |
| Deployment order | After this B1A review is accepted. Apply Up on the target database. Run the privilege tests before any process is pointed at the new login. Protected flag stays off |
| Rollback order | B1C must point pools back to the previous controller secret before B1B Down. Then run Down |
| Activation blockers | Controller acceptance of Q-XS-01..11 functions, of option A or B for the outbox, and of the predicate change. J review. No migration number yet. `BILLING_POD_PROTECTED_FLOW_ENABLED` stays false. No staging or production change in B1A |

Predicate remediation inside B1B follows `B1_BILLING_REPOSITORY_PREDICATE_CONTRACT.md`. It does not change `round2`, `CalculateSettlementTotalsDecimal`, or `CalculateItemAmounts`.

## B1C — Connection pool identity and legacy compatibility

Not started. Depends on B1B and on a controller-supplied secret. `B1C_IMPLEMENTATION_SCOPE_READY=YES` as a file list. Implementation is not authorized.

| Item | Value |
| --- | --- |
| Purpose | Make the billing process connect as `billing_runtime`, and as `billing_outbox_worker` when the worker is enabled |
| Exact files, later | `services/billing-register-service/internal/config`, `internal/platform/database`, `cmd/server/main.go`. Tests for missing DSN and for `current_user` |
| Schema changes | None |
| Migration scope | None |
| Tests | `B1-001`, `B1-014`, `B1-010`, `B1-011`, `B1-017`, `B1-018`, `B1-031`, `B1-032`, `B1-034` |
| Agent A | Provide the billing DSN secret and, for option A, the worker DSN secret. Both are outside the repository. Agent A also owns the gateway path that strips untrusted company headers. B1C does not implement GRANT-018 |
| Deployment order | After B1B Up and the privilege tests. Restart billing-register-service with the new secret. Flag stays off |
| Rollback order | Restore the previous DSN by a controller secret change and restart. Do that before B1B Down |
| Activation blockers | Missing secret fails startup. The process must not open the `freight` DSN, must not `SET ROLE`, and must not use the API DSN for worker statements. Two pools are required while option A stands, because one session has one `current_user` |

Startup checks:

- API pool `current_user` is `billing_runtime`.
- Worker pool `current_user` is `billing_outbox_worker` when the worker is enabled.
- A disabled worker does not open a worker pool and does not fall back to the API pool for claim.
- Any other `current_user` is not returned to a caller (`B1-014`, `B1-031`).

## Agent boundaries

**Agent A.** Gateway GRANT-018 and later secret delivery for B1C. B1A does not implement either. The dependency is the secret and the pool identity, sequenced after B1B.

**Agent B.** Document ownership from merged PR #429 stays as written. B1A does not change document writes. Q-XS-05 and Q-XS-06 read document existence only. They do not take the document `FOR UPDATE` lock that PR #429 uses on mutations. The later billing `FOR SHARE` reader remains the frozen A2G2 lock design and is not part of B1A.

**Agent C.** PR #432 (`discovery/cp02b-decision-writer-lock-v0.1a`, draft, head `23abd927326a2c0c64a0af1896b992a53c07921a` at the B1A baseline) continues the decision-writer lock discovery. B1A does not edit that branch and does not resync it.

Boundaries preserved for Agent C and for later B2:

- Dedicated shipment login remains required for shipment-service authority. `billing_runtime` is not that login.
- The decision writer stays a restricted boundary owned by the shipment side. B1A does not grant the billing login `INSERT` on `transport.transport_execution_pod_requirement_decisions`.
- The writer protocol remains execution, then revision, then action `FOR NO KEY UPDATE`, then a fresh read, then insert, in one transaction.
- Post-lock fresh read stays required. A snapshot taken before the wait is not authorization.
- Evidence revocation stays explicit: `REJECTED`, `ARCHIVED`, `CANCELLED`, `deleted_at`, intent not completed, revision not `ACTIVE`, membership `SUPERSEDED`, or a newer decision read after the action lock. A new `document_versions` row does not revoke pinned evidence.
- B1A implements neither the B2 writer nor the B2 reader.

## Runtime blockers that survive this plan

`BILLING_POD_PROTECTED_FLOW_ENABLED` stays off. `AUTOPILOT_ENABLED` stays off. `PAID_AUTOMATION_ENABLED` stays off. Financial runtime is not ready. Staging and production are unchanged by B1A.
