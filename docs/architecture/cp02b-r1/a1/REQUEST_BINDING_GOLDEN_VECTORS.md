# Request binding golden vectors (A1)

Preimage lines (joined by `\n`):

1. METHOD (uppercase)
2. concrete path with IDs
3. Idempotency-Key (may be empty string)
4. canonical JSON body
5. content_sha256 (lowercase hex or empty)
6. byte_size (decimal or empty)
7. upload_intent_id (or empty)
8. mime_type (or empty)

## Vector G1 — create

- method: `POST`
- path: `/api/v1/documents`
- idempotency: `idem-create-1`
- body: `{"owner_company_id":"11111111-1111-1111-1111-111111111111","related_entity_id":"22222222-2222-2222-2222-222222222222","related_entity_type":"SHIPMENT"}`
- file fields empty

Canonical body must sort keys alphabetically. Duplicate keys are rejected.

Unit tests in `packages/shared-go/writeauthority` assert:

- key order independence
- path substitution changes hash
- idempotency key changes hash
- trailing JSON rejected
- duplicate keys rejected (LF-2)
