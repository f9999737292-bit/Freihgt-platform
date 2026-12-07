# Agent A handoff — shipment resource proof

Agent A replaces `UnavailableAuthority` in `services/api-gateway/internal/writeauthorityissuer/authority.go`.
This document is the shipment-service contract. C1 does not change the gateway.

## Endpoint

`GET /internal/v1/shipments/{shipmentId}/resource-authority?company_id={uuid}`

Authentication: `X-Internal-Service-Token` (existing `internalauth`).  
`X-Internal-Service-Name`, `X-Company-ID`, and `X-User-ID` are ignored and are not authority.

Required header: `X-Tenant-ID` — the shipment tenant, not the operating tenant.

There is no public grant-mint route. POD grants are minted in-process by shipment-service and placed only on `X-Bintrans-Write-Grant` for the document-service hop.

## Request

No body.

| Input | Source |
| --- | --- |
| shipment id | path |
| shipment tenant | `X-Tenant-ID` |
| company | `company_id` query |

## Response 200

```json
{
  "shipment_id": "uuid",
  "tenant_id": "uuid",
  "party_company_ids": ["uuid"],
  "shipment_status": "IN_TRANSIT",
  "authority": "parent_shipment"
}
```

`authority=parent_shipment` is a create-parent fact. It is not a POD proof. `ConfirmOwnership` remains a narrower id/tenant read and is not this contract.

## POD proof endpoint

`POST /internal/v1/pod-authority/proofs`

Same internal token. Body:

```json
{
  "operating_tenant_id": "uuid",
  "execution_id": "uuid",
  "execution_action_id": "uuid",
  "shipment_id": "optional uuid assertion"
}
```

Response 200 is the server-owned pin set. `DOCUMENT_TENANT_ID` equals `OPERATING_TENANT_ID`. `SHIPMENT_TENANT_ID` may differ. Body UUIDs are assertions, not facts. A shipment assertion that does not match the action row is `409`.

## Authorization

- The company must be the shipper, consignee, or source carrier stored on the shipment.
- A cancelled or deleted shipment is denied.
- Company existence elsewhere is not authority.
- Missing or contradictory execution, action, revision, slot, relationship, driver, or vehicle facts are denied on the POD proof.

## Error mapping

| Condition | HTTP | code | reason |
| --- | --- | --- | --- |
| missing or wrong internal token | 401 | UNAUTHORIZED | — |
| malformed uuid | 400 | VALIDATION_ERROR | — |
| unknown shipment, foreign company, missing resource | 403 | FORBIDDEN | `authority_denied` |
| cancelled shipment | 403 | FORBIDDEN | `shipment_cancelled` |
| caller assertion does not match the row | 409 | CONFLICT | `request_binding` |
| database or issuer unavailable | 503 | UNAVAILABLE | `authority_unavailable` |
| `POST /internal/v1/pod-uploads` | 404 | NOT_FOUND | `legacy_pod_closed` |

Fail closed: a store error, a nil service, or more than one proof row returns 503 or 403 and never an allow. The response never contains a grant or a private key.

## Test vectors

1. Valid token, matching tenant, shipper `company_id` → 200 `parent_shipment`.
2. Same call with `X-Internal-Service-Name: attacker` and no token → 401.
3. Name header spoofed while the token is valid → still 200. The name is not the credential.
4. Random shipment UUID → 403 `authority_denied`.
5. POD proof with the shipment tenant sent as `operating_tenant_id` → 403.
6. `POST /internal/v1/pod-uploads` → 404 `legacy_pod_closed`.
