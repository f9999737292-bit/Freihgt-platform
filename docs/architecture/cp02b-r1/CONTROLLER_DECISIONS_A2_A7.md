# CP-02B R1 — Controller decisions A2–A7

These decisions are frozen for the R1 contract. Implementation remains unauthorized without a separate Controller GO.

| ID | Decision | Value |
|----|----------|-------|
| A2 | Document create parent | `SHIPMENT_ONLY_INITIAL_SCOPE` |
| A3 | Signature algorithm | `ED25519` (`alg=EdDSA`) |
| A4 | PLATFORM_ADMIN cross-company | `DEFAULT_DENY` |
| A5 | Max grant TTL | `60` seconds |
| A5 | Clock skew | `5` seconds |
| A6 | Orphan object cleanup owner | `DOCUMENT_SERVICE` (Agent B) |
| A7 | New POD financial evidence | `pod_delivery_action_evidence` |
| A7 | Legacy bypass allowed | `NO` |

Additional Controller freezes applied in R1:

- `REPLAY_PROTECTION=PERSISTENT_TRANSACTIONAL`
- `DOCUMENT_CREATE_IDEMPOTENCY=PERSISTENT`
- Document Service = `VERIFY_ONLY` (no private signing keys)
- API Gateway and Shipment Service = separate keys and issuer identities
- Per-issuer operation allowlists
- Reject arbitrary `alg` / `kid`
- Do not reuse ERP integration JWT as document write grant
