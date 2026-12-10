# CP-02B A1 — Shared Write Authority + Gateway Issuer

**Stage:** `COMMERCIAL-MVP-CP02B-A1-SHARED-WRITE-AUTHORITY-IMPLEMENTATION`  
**Contract:** [`../BINTRANS_CP02B_UNIFIED_AUTHORITY_CONTRACT_R1.md`](../../BINTRANS_CP02B_UNIFIED_AUTHORITY_CONTRACT_R1.md)  
**Package:** `packages/shared-go/writeauthority`  
**Gateway issuer:** `services/api-gateway/internal/writeauthorityissuer`

## What A1 delivers

- Ed25519 (`EdDSA`) WriteAuthorityGrant.v1 sign/verify library for Agents B and C
- Issuer operation allowlists (gateway document ops / shipment POD ops)
- Strict request binding + duplicate JSON key rejection (LF-2)
- Gateway issuer wiring behind `WRITE_AUTHORITY_ENABLED` (default **false**)
- Fail-closed create path until C1 shipment resource authority exists

## What A1 does **not** deliver

- Document-service verifier / route open (B1)
- Persistent jti spend ledger / create idempotency tables (B1; migrations GO required)
- Shipment proof API / POD grant mint (C1)
- Transport-flow E2E grant path (A2)
- Persistent replay protection claim (GRANT-012 deferred)

## Config (no production secrets in git)

| Env | Default | Meaning |
|-----|---------|---------|
| `WRITE_AUTHORITY_ENABLED` | `false` | When false, document proxy behaviour unchanged (PR #408 deny) |
| `WRITE_AUTHORITY_GATEWAY_KID` | empty | Required when enabled |
| `WRITE_AUTHORITY_GATEWAY_PRIVATE_KEY_PEM` | empty | PKCS8 Ed25519 PEM; required when enabled |

Document-service verify-only configuration uses **public** PEMs only (B1).

Downstream grant header: `X-Bintrans-Write-Grant` (never returned to browser clients).

## Guides

- [Agent B integration](AGENT_B_INTEGRATION.md)
- [Agent C integration](AGENT_C_INTEGRATION.md)
- [Claims schema](CLAIMS_SCHEMA.md)
- [Request binding golden vectors](REQUEST_BINDING_GOLDEN_VECTORS.md)
- [Limitations / TOCTOU honesty](../CONTRACT_LIMITATIONS.md)
