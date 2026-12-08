# CP-02B R1 — Migration design (no SQL files)

**CONTROLLER_MIGRATION_DESIGN_GO=YES**  
**CONTROLLER_MIGRATION_IMPLEMENTATION_GO=NO**  
**MIGRATION_HEAD_PIN=000105** (unchanged by this publication)

## Proposed numbers

| Number | Table | Purpose |
|--------|-------|---------|
| **000106** | `documents.write_grant_spent` | Persistent single-use jti spend, same TX as business mutation |
| **000107** | `documents.document_create_idempotency` | Persistent create idempotency by `(tenant_id, company_id, idempotency_key)` |

Full column/uniqueness/RLS/retention/UP-DOWN rules: see unified contract §8.

## Collision checks (publication R2)

### MIGRATION_FILE_COLLISION

- `origin/main` head files end at `000105_platform_postgres_role_foundation_v0_2_i1`
- No `000106*` / `000107*` files on `origin/main`
- Open PR file scan: **0** PRs contain `migrations/000106+` paths
- Result: **CLEAR**

### MIGRATION_NUMBER_RESERVATION_COLLISION

Documented mentions of `000106` on `origin/main` were checked (EDO rebaseline, analytics carrier score, platform award-lock identity, TMS control-tower shadow, autopilot queue compatibility). They state that **`000106` is not assigned / not added / blocked for that stage**, not that another track owns the number.

Open PR titles/bodies: **0** hits reserving `000106+`.

Tracking quarantine / tracking authority / EDO / Platform Foundation open docs follow the platform rule: **numbers are not reserved by docs; implementers take the next free number at implementation time**.

- Result: **CLEAR_NO_HARD_RESERVATION_FOUND**
- `TRACKING_000106_RESERVATION=NOT_FOUND_AS_HARD_RESERVE`

If Controller later records a hard reservation for another track, CP-02B must renumber — do not edit foreign reserves in this package. Alternate candidates if needed: **000108 / 000109** (only after Controller decision).

## E2E pin transition plan (future)

1. Keep E2E `standSchemaVersion = 105` / last file prefix `000105_` until Controller `MIGRATION_IMPLEMENTATION_GO`.
2. When 000106+000107 land on main, open a dedicated docs/test pin PR that:
   - updates E2E stand schema expectation to the new head;
   - re-runs transport-flow against the new head;
   - does not mix product grant implementation with pin bump unless Controller allows.
3. No pin change in this publication PR.
