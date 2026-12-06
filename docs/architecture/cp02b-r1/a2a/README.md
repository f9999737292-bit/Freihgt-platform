# CP-02B A2A — Gateway Resource Authority Integration

Stage: `COMMERCIAL-MVP-CP02B-A2A-GATEWAY-RESOURCE-AUTHORITY-INTEGRATION`

## Scope

Replaces gateway `UnavailableAuthority` with a real shipment-service parent-proof client for `document.create` grant minting. Closes MF-A1-001.

## Behaviour

- Create path calls `GET /internal/v1/shipments/{id}/resource-authority?company_id=` with configured `X-Internal-Service-Token` and verified JWT `X-Tenant-ID`.
- Response must match requested shipment/tenant, include company in `party_company_ids`, `authority=parent_shipment`, and non-cancelled/deleted status.
- Non-create document operations require `DocumentResourceAuthority`. A2A keeps `UnavailableDocumentAuthority` (fail-closed) — shipment parent proof is not a universal document allow.
- `WRITE_AUTHORITY_ENABLED` remains default `false`.
- Shared `writeauthority` API unchanged. No migrations. No public grant API.

## Remaining dependency

Document-service ownership client for the six non-create document operations (tracked for a later stage). Until then those operations stay DENY with `document resource authority is unavailable` when issuer is enabled.
