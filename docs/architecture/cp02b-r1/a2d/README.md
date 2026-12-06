# CP-02B A2D — Gateway Document Ownership Integration

Stage: `COMMERCIAL-MVP-CP02B-A2D-GATEWAY-DOCUMENT-OWNERSHIP-INTEGRATION`

## Scope

Replaces gateway `UnavailableDocumentAuthority` with a redirect-safe `DocumentAuthorityClient` that consumes the A2B ownership endpoint for the six non-create document operations.

Exact contract source: `docs/architecture/cp02b-r1/a2b/DOCUMENT_OWNERSHIP_AUTHORITY.md` on dependency PR #427 (`3bdceb17…`). Do not use the superseded A2A proposed handoff as the contract.

## Behaviour

- Non-create ops call `GET /internal/v1/documents/{id}/write-authority` with dedicated `DOCUMENT_OWNERSHIP_GATEWAY_TOKEN`, `X-Internal-Service-Name: api-gateway`, and verified JWT `X-Tenant-ID`.
- Accept only HTTP 200 with `authority=document_owner` and matching identifiers/operation (plus finalize attachment draft status).
- `document.create` continues to use shipment parent proof only.
- `WRITE_AUTHORITY_ENABLED` remains default `false`.
- Shared `writeauthority` API unchanged. No Document Service changes in this PR.

## Merge gate

A2D may merge only after PR #427 is accepted, main is resynced, and Agent J audits this gateway PR independently.
