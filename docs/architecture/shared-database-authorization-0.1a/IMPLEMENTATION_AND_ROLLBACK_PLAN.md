# Implementation and rollback plan (future)

**IMPLEMENTATION_AUTHORIZED=NO.** No migration numbers reserved. Stages are logical only.

## Stage 0 — Docs / Controller freeze (this package)

| | |
| --- | --- |
| SCOPE | Shared authority contract discovery |
| REQUIRED_FILES | This doc set under `docs/architecture/shared-database-authorization-0.1a/` |
| DEPENDENCIES | None |
| REQUIRED_MIGRATION_SCOPE | None |
| REQUIRED_TESTS | None |
| REQUIRED_APPROVALS | Controller + J review |
| ROLLBACK_ORDER | Delete/revert docs branch |
| ACTIVATION_BLOCKERS | N/A |

## Stage 1 — Issuer foundation

| | |
| --- | --- |
| SCOPE | Trusted issuer API/path; actor attestation from Gateway/Identity; grant mint ACL |
| REQUIRED_FILES | Issuer service modules; shared grant DTO; no product writers yet |
| DEPENDENCIES | Stage 0 freeze; Identity/Gateway contracts |
| REQUIRED_MIGRATION_SCOPE | Grant catalog schema only (future number TBD — **not reserved**) |
| REQUIRED_TESTS | AUTH-009, AUTH-010, AUTH-011 |
| REQUIRED_APPROVALS | Controller; security review |
| ROLLBACK_ORDER | Disable issuer route → drop unused grant objects if unused |
| ACTIVATION_BLOCKERS | No consumer EXECUTE; runtime mint denied |

## Stage 2 — Grant storage and validation

| | |
| --- | --- |
| SCOPE | Storage, revoke, spend, validation functions owned by restricted owner |
| REQUIRED_FILES | Migrations (TBD); validation SQL; app client helpers |
| DEPENDENCIES | Stage 1 |
| REQUIRED_MIGRATION_SCOPE | Grant tables + constraints + revoke/spend |
| REQUIRED_TESTS | AUTH-001..008, AUTH-012, AUTH-015..018, AUTH-021..022 |
| REQUIRED_APPROVALS | Controller; J |
| ROLLBACK_ORDER | Stop issuance → drain → revert migration if never activated |
| ACTIVATION_BLOCKERS | Service integrations not yet wired |

## Stage 3 — Dedicated identities

| | |
| --- | --- |
| SCOPE | LOGIN splits; NOLOGIN owners; pool boundaries; secret isolation |
| REQUIRED_FILES | Role migrations (TBD); deploy secrets plumbing |
| DEPENDENCIES | Stage 2 design; ops readiness |
| REQUIRED_MIGRATION_SCOPE | Roles/grants minimized |
| REQUIRED_TESTS | AUTH-013, AUTH-019, AUTH-023 |
| REQUIRED_APPROVALS | Controller; ops |
| ROLLBACK_ORDER | Re-point pools carefully; never share freight fallback |
| ACTIVATION_BLOCKERS | Credential rotation plan |

## Stage 4 — Service-specific integrations

| | |
| --- | --- |
| SCOPE | Profiles: Document (compat), Decision Writer, Billing read/write, Outbox |
| REQUIRED_FILES | Per-service glue; restricted entrypoints |
| DEPENDENCIES | Stages 1–3; Agent B/C/G readiness |
| REQUIRED_MIGRATION_SCOPE | Per-entrypoint only as approved |
| REQUIRED_TESTS | AUTH-005, AUTH-006, AUTH-014, AUTH-020, AUTH-024, AUTH-025 + service suites |
| REQUIRED_APPROVALS | Per-service Controller gate |
| ROLLBACK_ORDER | Disable entrypoints → revoke EXECUTE → leave grants inert |
| ACTIVATION_BLOCKERS | GRANT-018/019/020 closure plan for Document; B1A residual; DWL decisions |

## Stage 5 — Independent acceptance

| | |
| --- | --- |
| SCOPE | AUTH-001..025 in disposable env; CI gates |
| REQUIRED_FILES | Test harness; evidence packs |
| DEPENDENCIES | Stage 4 behind feature flags |
| REQUIRED_MIGRATION_SCOPE | None new ideally |
| REQUIRED_TESTS | Full AUTH matrix |
| REQUIRED_APPROVALS | Controller sign-off |
| ROLLBACK_ORDER | Feature flag off |
| ACTIVATION_BLOCKERS | Local Docker coordination with Agent H; no staging/prod without auth |

## Separation reminder

Issuer foundation → Grant storage/validation → Dedicated identities → Service integrations → Independent acceptance.

Do **not** activate write authority or financial runtime in discovery.
