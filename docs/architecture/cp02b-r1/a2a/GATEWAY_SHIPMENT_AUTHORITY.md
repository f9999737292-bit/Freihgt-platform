# Gateway shipment resource authority client

## Endpoint (C1 handoff)

`GET {SHIPMENT_SERVICE_URL}/internal/v1/shipments/{shipmentId}/resource-authority?company_id={uuid}`

| Header | Source |
| --- | --- |
| `X-Internal-Service-Token` | configured `INTERNAL_SERVICE_TOKEN` |
| `X-Tenant-ID` | verified JWT tenant from gateway auth context |

Client must not forward client-supplied `X-User-ID`, `X-Company-ID`, or forged tenant headers.

## Validation (fail closed)

- HTTP 200 JSON only for allow path
- `authority` must equal `parent_shipment`
- `shipment_id` and `tenant_id` must equal requested values
- `company_id` must appear in `party_company_ids`
- `shipment_status` must not be empty / `CANCELLED` / `DELETED`
- redirects leave configured origin → unavailable (credentials not forwarded)
- timeout / invalid JSON / 5xx / 401 → unavailable
- 403 / 404 / 409 / 400 → denied

## Wiring

`services/api-gateway/internal/http/router.go` → `newDocumentWriteAuthorityIssuer` constructs `ShipmentAuthorityClient` when `WRITE_AUTHORITY_ENABLED=true`.
