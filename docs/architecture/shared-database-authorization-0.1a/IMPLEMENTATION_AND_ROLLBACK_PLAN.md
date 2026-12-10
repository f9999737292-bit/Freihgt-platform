# Implementation and rollback plan (future)

**IMPLEMENTATION_AUTHORIZED=NO.** **RUNTIME_ACTIVATION_AUTHORIZED=NO.**  
No migration numbers reserved. Stage names are a **proposed sequence only** — not started; no dates.

Canonical Controller sequence (AUTH-0.1B … AUTH-0.4B) is also recorded in `CONTROLLER_DECISIONS_AND_IMPLEMENTATION_GATES.md`.

## AUTH-0.1A — Discovery + Controller alignment (this package)

| | |
| --- | --- |
| SCOPE | Architecture docs; AUTH-C001..011; review packages |
| REQUIRED_FILES | `docs/architecture/shared-database-authorization-0.1a/*` |
| DEPENDENCIES | None |
| REQUIRED_MIGRATION_SCOPE | None |
| REQUIRED_TESTS | None |
| REQUIRED_APPROVALS | Controller publication; then B/C/G/J reviews |
| ROLLBACK_ORDER | Revert docs PR |
| ACTIVATION_BLOCKERS | N/A |

## AUTH-0.1B — Independent architecture acceptance and compatibility review

| | |
| --- | --- |
| SCOPE | Agent B/C/G/J reviews; architecture PASS only |
| DEPENDENCIES | Draft PR of 0.1A; AUTH-C011 |
| REQUIRED_MIGRATION_SCOPE | None |
| REQUIRED_TESTS | None (review) |
| REQUIRED_APPROVALS | J + Controller |
| ACTIVATION_BLOCKERS | Any HIGH residual left open by J |

## AUTH-0.2A — Trusted issuer foundation

| | |
| --- | --- |
| SCOPE | Trusted issuer identity/path; membership-backed mint ACL |
| DEPENDENCIES | AUTH-0.1B PASS; AUTH-C008 |
| REQUIRED_MIGRATION_SCOPE | TBD later — **not reserved** |
| REQUIRED_TESTS | AUTH-009..011, AUTH-026..027 |
| REQUIRED_APPROVALS | Controller; J |
| ACTIVATION_BLOCKERS | Issuer compromise boundary incomplete |

## AUTH-0.2B — Scoped grant storage and validation

| | |
| --- | --- |
| SCOPE | Grant tables, revoke, validate; owner NOLOGIN |
| DEPENDENCIES | AUTH-0.2A |
| REQUIRED_TESTS | AUTH-001..008, AUTH-012, AUTH-030, AUTH-033 |
| ACTIVATION_BLOCKERS | No service EXECUTE yet |

## AUTH-0.2C — Transaction, replay and revocation safety

| | |
| --- | --- |
| SCOPE | Post-lock revalidation; SAVEPOINT; concurrent consume; unknown outcome |
| DEPENDENCIES | AUTH-0.2B; C-009/C-010 gates |
| REQUIRED_TESTS | AUTH-015..018, AUTH-021..022, AUTH-028..029, AUTH-031, AUTH-035 |
| ACTIVATION_BLOCKERS | SAVEPOINT safety proof not yet executed |

## AUTH-0.3A — Dedicated database identities

| | |
| --- | --- |
| SCOPE | Shipment/Billing/Outbox/Document/Issuer LOGINs; NOLOGIN owners |
| DEPENDENCIES | AUTH-0.2C; AUTH-C005 |
| REQUIRED_TESTS | AUTH-013, AUTH-019, AUTH-023, AUTH-032, AUTH-034 |
| ACTIVATION_BLOCKERS | Shared freight fallback must remain denied |

## AUTH-0.3B — Shipment restricted decision writer integration

| | |
| --- | --- |
| SCOPE | PROFILE_SHIPMENT_DECISION_WRITER + C-001..011 |
| DEPENDENCIES | AUTH-0.3A; Agent C review |
| ACTIVATION_BLOCKERS | Confused-deputy residual; writer not authorized yet |

## AUTH-0.3C — Billing restricted authority integration

| | |
| --- | --- |
| SCOPE | Billing read/write profiles; Q-XS families; B1B-3 |
| DEPENDENCIES | AUTH-0.3A; AUTH-C009/C010; Agent G; B1B-1 may proceed independently |
| ACTIVATION_BLOCKERS | No unauthorized EXECUTE; financial activation separate GO |

## AUTH-0.3D — Document profile compatibility and integration

| | |
| --- | --- |
| SCOPE | Document profile only; no expansion |
| DEPENDENCIES | AUTH-0.2B+; Agent B; GRANT-018/019/020 plan |
| REQUIRED_TESTS | AUTH-024, AUTH-033 |
| ACTIVATION_BLOCKERS | Write authority runtime remains fail-closed without separate GO |

## AUTH-0.4A — Cross-service security acceptance

| | |
| --- | --- |
| SCOPE | AUTH-001..035 in disposable env |
| DEPENDENCIES | AUTH-0.3* behind flags |
| REQUIRED_TESTS | Full matrix |
| ACTIVATION_BLOCKERS | Agent H Docker coordination |

## AUTH-0.4B — Controlled inactive runtime integration

| | |
| --- | --- |
| SCOPE | Wire inactive paths; flags off |
| DEPENDENCIES | AUTH-0.4A PASS |
| ACTIVATION_BLOCKERS | `RUNTIME_ACTIVATION_AUTHORIZED` remains NO until separate Controller GO |

Do **not** activate write authority or financial runtime from this documentation track.
