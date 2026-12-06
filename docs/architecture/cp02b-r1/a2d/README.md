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

## Token configuration

`DOCUMENT_OWNERSHIP_GATEWAY_TOKEN` is required when `WRITE_AUTHORITY_ENABLED=true` and must be distinct from Gateway-configured `INTERNAL_SERVICE_TOKEN`, `TRACKING_INTERNAL_SERVICE_TOKEN`, and `ANALYTICS_GATEWAY_CALLER_TOKEN`. `X-Internal-Service-Name` is not a credential.

Deployment validation dependency (outside Gateway Load): document-service must be configured with the same dedicated ownership token value. Gateway does not load foreign document-service secrets solely for comparison.

## Strict ownership JSON

Ownership HTTP 200 bodies reject duplicate keys, case-variant key collisions, trailing JSON, malformed JSON, missing mandatory fields, and oversized payloads before semantic validation.

## Version binding

Optional `document_version_id` is forwarded for server-side membership checks. Response `document_version` (int) is not treated as equivalent to `document_version_id` (UUID).

## Merge / activation gate

Depends on PR #427 (merged) and PR #429 mutation-policy remediation. Runtime activation remains forbidden until J-A2B-LOW-R1-001/002 and independent J re-audit of this PR are closed.
