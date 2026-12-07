# WriteAuthorityGrant.v1 claims

| Claim | Type | Notes |
|-------|------|-------|
| iss | string | `bintrans/api-gateway` or `bintrans/shipment-service` |
| aud | string | `bintrans/document-service` |
| kid | string | bound to issuer in key registry |
| sub | uuid | user or service principal |
| act_kind | string | `USER` \| `SERVICE` |
| act_service | string | `api-gateway` \| `shipment-service` |
| tenant_id | uuid | DOCUMENT_TENANT_ID |
| company_id | uuid | granted company |
| operation | string | allowlisted enum |
| resource_type | string | parent_resource \| document \| attachment \| upload_intent \| execution_action |
| resource_id | uuid\|null | null for document.create |
| resource_binding | object | canonical JSON object |
| iat | int64 | unix seconds |
| exp | int64 | iat+ttl; ttl≤60 |
| jti | uuid | single-use (spend in B1) |
| request_binding_hash | string | sha256 hex of request binding preimage |

JWS header: `alg=EdDSA`, `typ=write-authority+jwt`, `kid=<id>`.
