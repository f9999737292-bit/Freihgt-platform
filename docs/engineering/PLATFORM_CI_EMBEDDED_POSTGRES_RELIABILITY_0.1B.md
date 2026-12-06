# PLATFORM-CI-EMBEDDED-POSTGRES-RELIABILITY-0.1B

## Problem

Control Tower `executiontracking` integration tests always started
`github.com/fergusstrange/embedded-postgres` with binary pin `16.4.0`, even when
GitHub Actions already provided `postgres:16` via `TEST_DATABASE_URL` and
`REQUIRE_TEST_DATABASE=1`. Maven Central fetch failures surfaced as the opaque
error `start postgres: no version found matching 16.4.0`.

## 0.1B fix (Control Tower only)

`startExecutionPostgres()` now implements:

| Mode | Condition | Behavior |
|------|-----------|----------|
| A | `REQUIRE_TEST_DATABASE=1` | Require `TEST_DATABASE_URL`; use disposable DB on the service container; **no** embedded download/fallback |
| B | `TEST_DATABASE_URL` set | Use external disposable DB; **no** embedded fallback on connect failure |
| C | neither | Preserve local embedded PostgreSQL `V16` (`16.4.0`) |

Mode C bootstrap catalog is `freight_test` (same allowlisted admin/bootstrap name as
Modes A/B). The previous embedded-only catalog `freight_ct_test` was rejected by
effective driver validation after embedded start (J-CI-PG-R3-001 / LOW-003).

Safety (0.1B-R2):

- Validate **effective pgx driver config** after `ParseConfig` (not URL hostname alone)
- Strict allowlist of connection formats/keywords; reject host/db/user/port query overrides,
  multi-host, unix sockets, `service`/`passfile`, and non-`sslmode=disable`
- Admin bootstrap DB allowlist: `postgres`, `freight_test`; user allowlist: `rfx_test`, `freight`, `postgres`
- Owned disposable databases (`freight_ct_exec_*`): CREATE success flag required before DROP;
  name collision does not authorize cleanup
- Cleanup failures are reported via `t.Errorf` with redacted secrets (no silent ignore)
- Invalid `REQUIRE_TEST_DATABASE` values fail closed (no silent disable of required mode)

### Network isolation contract

Loopback alone does **not** prove the PostgreSQL instance belongs to the test run.
External Modes A/B are supported only against an explicitly dedicated disposable test
instance (GitHub Actions `postgres:16` service container or an equivalent isolated local
test database). Do not point `TEST_DATABASE_URL` at staging or production.

## Out of scope for 0.1B

- Other microservices still using embedded PostgreSQL
- Binary caching / mirrors / library upgrades
- PostgreSQL version pin changes
- PR #429 product merge

## Recommended 0.1C

Extend the same Modes A/B/C contract to remaining embedded callers
(shipment/document/tracking/NLO/rfx/CT automation) with inventory-driven rollout.
