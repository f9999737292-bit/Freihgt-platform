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
| `CANONICAL_FINDINGS_REGISTER_R3.md` | Controller finding identifiers and the separate key-share correction |
| `A2G2_0_1B1_IMPLEMENTATION_CONTRACT.md` | Login and legacy-privilege plan. Not implemented |

R2 froze the reviewed head `4e56aa55334ae5b79cf00e95b94a5d911d0fcd0f` on main `69e704a10073eca7e32750e3d4598257a45f95ab`. PR #429 later merged as `64c4cf1b8df9774448f61ec6cac0bc5b0f8a51ae`, and R4 includes that main. PR #430 merged as `329a617ee2531c7312835ca2ed2d19efeee6ae14`, and R5 includes that main. PR #430 changes the control-tower test database URL only. It adds no migration and does not change the frozen billing decisions. Evidence stays immutable, `CANCELLED`, `ARCHIVED`, and `REJECTED` stay financial revocations, and the billing protected flag stays off. Migration head remains `000108`. E2E pin remains `108` in `tests/bintrans-e2e-transport-flow/stand_guard.go`.
