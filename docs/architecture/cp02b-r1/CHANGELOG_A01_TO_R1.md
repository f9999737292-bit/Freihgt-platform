# CP-02B — Changelog A0.1 → R1 (12 items)

Baseline for both: `7755812522a788e54a123ed01991e8e39f0c1d53`.

| # | Topic | A0.1 | R1 frozen |
|---|-------|------|-----------|
| 1 | Signature algorithm | HS256 dedicated shared secret | **Ed25519** / JWS `alg=EdDSA`; reject other algs |
| 2 | Issuers | api-gateway only | **api-gateway** (document ops) **+ shipment-service** (POD ops); separate keys/identities |
| 3 | Create parent | SHIPMENT \| TRANSPORT_ORDER \| RFX_EVENT | **SHIPMENT only** (initial scope) |
| 4 | Shared package | `packages/shared-go/documentwritegrant` | **`packages/shared-go/writeauthority`** |
| 5 | Max TTL | 120s | **60s** (+ clock skew 5s) |
| 6 | Replay store | DB or cache | **Persistent transactional** `documents.write_grant_spent` |
| 7 | Document create idempotency | absent / jti-only | **Persistent** `documents.document_create_idempotency` |
| 8 | Migration stance | CONDITIONAL / DEFAULT_NO | **DESIGN YES / IMPLEMENT NO** (proposed `000106`, `000107`) |
| 9 | POD operations | `POD_UPLOAD_*`; unification deferred | **`pod.action.intent/content/complete`** issued by shipment-service |
| 10 | Claims | optional request binding; fewer actor fields | **Required** `kid`, `act_kind`, `act_service`, `resource_binding`, `request_binding_hash` |
| 11 | PLATFORM_ADMIN cross-company | OPEN / policy decision required | **DEFAULT_DENY** |
| 12 | PR sequence | A → C → A → B → E2E | **A1 → C1 → B1 → A2** (J per PR) |

Preserved from A0.1: PR #408 fail-closed baseline; no header authority; document-service VERIFY_ONLY / must not mint; TTL alone is not replay protection; audience `bintrans/document-service`; GRANT-001…020; J-W1.3-M001 not imported as grant trust root.
