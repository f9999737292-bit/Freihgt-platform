# CP-02B R1 — Implementation ownership matrix

| AGENT | SERVICE | FILE_SCOPE | INTERFACE_OWNER | DEPENDENCIES | IMPLEMENTATION_TASK | ACCEPTANCE_TESTS |
|-------|---------|------------|-----------------|--------------|---------------------|------------------|
| A | shared-go | `packages/shared-go/writeauthority/**` | A | none | Claims/sign/verify/RBH; Ed25519 helpers | Unit crypto; alg/kid reject |
| A | api-gateway | gateway auth, companycontext, document grant mint paths | A | writeauthority; identity membership | Issue document-op grants | Issuer allowlist; membership deny; header strip |
| A | e2e | `tests/bintrans-e2e-transport-flow/**` | A | B verifier + C POD issuer | HTTP grant path; remove SQL POD fixture | GRANT-018; finance on evidence |
| B | document-service | router/handlers/services/verifier/spend/idempotency/POD verify/cleanup | B | writeauthority (import only) | Verifier allow-path; transactional spend | GRANT-001…020 (unit/service) |
| B | migrations (later) | `000106*`, `000107*` | B | Controller IMPLEMENTATION_GO | Tables + RLS/grants | Up/down tests |
| C | shipment-service | proof reader; POD grant mint; delivery/POD guards | C | writeauthority | Resource proof + POD issuer | Pin mismatch; revoke; version fence |
| J | n/a | review only | J | this package + impl PRs | Targeted contract + PR security review | Review verdicts |

## Shared-file conflict ban

| File / area | Sole editor |
|-------------|-------------|
| `packages/shared-go/writeauthority/**` | A |
| `services/api-gateway/internal/http/router.go` (+ document/POD gateway clients) | A |
| `services/document-service/internal/http/router.go` | B |
| `document_write_authority.go` / POD evidence handlers/services | B |
| shipment proof/issuer + shipment router hooks | C |
| `tests/bintrans-e2e-transport-flow/transport_flow_test.go` | A (after B+C) |
| `internalauth` / `integrationauth` | read-only unless Controller GO |

## PR sequence

1. **PR-A1** — writeauthority + gateway document grant issuance  
2. **PR-C1** — shipment proof + POD grant issuance  
3. **PR-B1** — document verifier + storage (migrations only with IMPLEMENTATION_GO)  
4. **PR-A2** — E2E transport-flow grant path  

Merge order: A1 → C1 → B1 → A2. Agent J reviews each PR.
