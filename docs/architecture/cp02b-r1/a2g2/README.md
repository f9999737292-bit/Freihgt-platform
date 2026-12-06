# A2G2 transactional POD authority 0.1A-R2

Decision freeze on the 0.1A discovery. Baseline remains `origin/main` `69e704a10073eca7e32750e3d4598257a45f95ab`. Previous discovery head `9f6077124ed2265fa33d64cac03c145c3ea3f6b7`. No product code, migration, role, or grant is added here. Implementation is not authorized.

`BILLING_POD_PROTECTED_FLOW_ENABLED` stays unset. `podguard.ProductionGate(false)` is the production wiring in `services/billing-register-service/cmd/server/main.go`. A true flag still constructs `UnavailableAuthority` and fails closed. `LIVE_READER_WIRED=NO`. `FULL_TRANSACTIONAL_AUTHORITY_READY=NO`.

| Document | What it fixes in design |
| --- | --- |
| `TRANSACTIONAL_POD_AUTHORITY.md` | Server-owned reader, Admit versus Recheck, QuerierFrom |
| `DATABASE_PRIVILEGE_AND_TENANT_ISOLATION.md` | Options A, B, and C, and the recommended execute-only definer |
| `TRANSACTION_LOCK_ORDER.md` | Stale window after Recheck, locks, deadlocks, idempotency |
| `FIVE_PATH_AUTHORIZATION.md` | The five billing writes and the bypasses that remain |
| `LOCK_COMPATIBILITY_MATRIX.md` | `FOR KEY SHARE` does not block a non-key update. `FOR SHARE` is the reader lock |
| `CONTROLLER_DECISIONS_0_1A_R2.md` | Decisions 001 through 006 |
| `INTEGRATION_TEST_MATRIX.md` | A2G2-001..045, specified and not executed |
| `MIGRATION_PROPOSAL.md` | UP/DOWN contract without a number and without a file |
| `AGENT_C_DEPENDENCY.md` | Shipment status owner versus billing |
| `THREAT_MODEL_AND_SCOPE_0_1B.md` | Residual risks and the later implementation slice |

Parallel drafts that do not move this baseline: PR #429 (`8440a56f1199e965ab7f9037f1dfd5d8defc66a1`, document mutation alignment) and PR #430 (`1508fa16a64ba10e923b19563afb0ca927d03238`, control-tower CI database URL). Neither is merged. Migration head on `main` remains `000108`. E2E pin remains `108` in `tests/bintrans-e2e-transport-flow/stand_guard.go`.
