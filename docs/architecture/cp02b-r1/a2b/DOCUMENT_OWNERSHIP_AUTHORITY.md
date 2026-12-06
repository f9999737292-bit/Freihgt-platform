# CP-02B A2B — Document ownership authority

Stage: `COMMERCIAL-MVP-CP02B-A2B-DOCUMENT-RESOURCE-OWNERSHIP-AUTHORITY`

This is the read-only proof Agent A consumes for the six non-create document operations. It closes the document-service side of J-A2A-LOW-001. It is not a write grant, not RBAC, and not permission to skip the B1 checks inside Document Service.

`WRITE_AUTHORITY_*` keys stay empty. `DOCUMENT_OWNERSHIP_GATEWAY_TOKEN` empty denies every call. Neither variable turns write routes on.

## Endpoint

`GET /internal/v1/documents/{documentId}/write-authority`

Not mounted under a public `/api` or `/v1` document route.

### Authentication

| Header | Rule |
| --- | --- |
| `X-Internal-Service-Token` | Must equal `DOCUMENT_OWNERSHIP_GATEWAY_TOKEN`. Empty configuration denies every call. |
| `X-Internal-Service-Name` | Must equal `api-gateway` after the token matches. The name alone is not a credential. Any other name is the same 401 as a missing token. |
| `X-Tenant-ID` | Trusted tenant from the gateway JWT context. Required UUID. Not taken from the query or body. |
| `X-Company-ID`, `X-User-ID`, `X-Role` | Ignored. `PLATFORM_ADMIN` does not widen ownership. |

The shipment POD token is not accepted here.

### Query

| Name | Required | Rule |
| --- | --- | --- |
| `company_id` | yes | UUID compared with `documents.documents.owner_company_id`. |
| `operation` | yes | One of the six operations below. `document.create` and any other value are denied. |
| `attachment_id` | finalize only | Required for `document.attachment.finalize`. Present on any other operation is denied. |
| `document_version_id` | no | When present, the version row must belong to the document. |
| `shipment_id` | no | When present, it must equal the server shipment binding. |

### Response 200

```json
{
  "authority": "document_owner",
  "document_id": "33333333-3333-4333-8333-333333333333",
  "tenant_id": "11111111-1111-4111-8111-111111111111",
  "owner_company_id": "22222222-2222-4222-8222-222222222222",
  "document_status": "DRAFT",
  "document_version": 4,
  "related_entity_type": "SHIPMENT",
  "related_entity_id": "44444444-4444-4444-8444-444444444444",
  "shipment_id": "44444444-4444-4444-8444-444444444444",
  "operation": "document.file.upload"
}
```

Finalize adds `attachment_id` and `attachment_status` (`DRAFT`). No document number, body, file name, checksum, or storage key is returned. `shipment_id` is set only when `related_entity_type` is `SHIPMENT`.

### Errors

| Status | Body | When |
| --- | --- | --- |
| 401 | `internal service authentication failed` | Missing token, wrong token, empty configuration, or service-name spoof. Bodies match. |
| 403 | `document resource authority denied` | Unknown operation, bad UUID, missing tenant, foreign tenant, foreign company, deleted row, wrong attachment, ineligible state, shipment mismatch. Bodies match. Missing and foreign resources are not distinguishable. |
| 503 | `document resource authority is unavailable` | Repository error, or finalize requested before the attachment reader is configured. |

Proof does not expire into a stored grant. Document Service repeats company, resource, and business-state checks on the later mutation.

## Operation matrix

Server status is read from the non-deleted row in the trusted tenant.

| Operation | Document status | Attachment | Extra server check |
| --- | --- | --- | --- |
| `document.file.upload` | `DRAFT`, `REJECTED`, `READY_FOR_SIGNING`, `SIGNING_IN_PROGRESS` | must be absent | optional version must belong to the document |
| `document.attachment.create` | same as upload | must be absent | optional version must belong to the document |
| `document.attachment.finalize` | same as upload | `DRAFT` and `document_id` + `tenant_id` match | attachment on another document is denied |
| `document.ready_for_signing` | `DRAFT` | must be absent | at least one `document_versions` row |
| `document.cancel` | not `SIGNED`, `ARCHIVED`, or `CANCELLED` | must be absent | |
| `document.archive` | `SIGNED` or `ACCEPTED` | must be absent | |

Deleted rows (`deleted_at` not null) use the same 403 as a missing id. The lookup is `id` + `tenant_id` + `deleted_at IS NULL`.

## Golden vectors

Tenant `11111111-1111-4111-8111-111111111111`, company `22222222-2222-4222-8222-222222222222`, document `33333333-3333-4333-8333-333333333333`, shipment `44444444-4444-4444-8444-444444444444`, attachment `55555555-5555-4555-8555-555555555555`.

| ID | Result |
| --- | --- |
| A2B-001 | Owner, tenant, and `document.file.upload` → 200 `authority=document_owner` |
| A2B-002 | Other `X-Tenant-ID` → 403 |
| A2B-003 | Other `company_id` → 403, same body as a missing document |
| A2B-004 | No `X-Internal-Service-Token` → 401 |
| A2B-005 | Name `api-gateway` without token, or token with name `shipment-service` → same 401 |
| A2B-006 | Finalize attachment that belongs to another document → 403 |
| A2B-007 | `deleted_at` set → 403 |
| A2B-008 | `document.create` → 403 |
| A2B-009 | `document.ready_for_signing` when status is `SIGNED` → 403 |
| A2B-010 | Finalize when attachment status is `FINALIZED` → 403 |
| A2B-011 | Repository error → 503 |
| A2B-012 | Proof performs no insert, update, or delete |
| A2B-013 | All six operations return a proof on an eligible row |
| A2B-014 | Existing B1 write-authority tests stay in place |

## Agent A integration

Keep `UnavailableDocumentAuthority` until this endpoint is called. `ProveDocumentWrite` on current main does not carry `operation`; the client has to pass it. Suggested call, after membership and RBAC, and only when `WRITE_AUTHORITY_ENABLED=true`:

`GET {DOCUMENT_SERVICE_URL}/internal/v1/documents/{documentId}/write-authority?company_id={company}&operation={operation}`

Add `&attachment_id=` for finalize. Send `X-Internal-Service-Token` from the gateway ownership token and `X-Internal-Service-Name: api-gateway`. Set `X-Tenant-ID` from the verified JWT. Do not forward client tenant, company, or user headers as the proof source.

Accept only HTTP 200 with `authority=document_owner`, and require `document_id`, `tenant_id`, `owner_company_id`, and `operation` to equal the request. For finalize, require `attachment_id` and `attachment_status=DRAFT`. Map 403 to deny and 401/503/timeout to unavailable. Do not cache the proof. Do not log the token or treat the JSON as a write grant. B1 still verifies the grant and the same resource before mutation.

Gateway, shipment-service, and `packages/shared-go/writeauthority` are unchanged in this change.

## Protected mutation alignment

J-A2B-MED-001. A verified grant does not replace the current server status. When a grant is present, `document.file.upload`, `document.attachment.create`, and `document.attachment.finalize` use `domain.AllowOwnershipState` — the same predicate as this proof. The allowed statuses are not wider than the matrix above.

The repository locks the live document row (`id`, `tenant_id`, `deleted_at IS NULL`, `FOR UPDATE`) and repeats tenant, owner company, operation, status, and any supplied version binding before the new row is written. A rejected check rolls the transaction back, including the grant spend. An already committed grant replay still returns the original row and does not apply this denial.

An attachment create that already matches its idempotency key returns that row and does not store a new object. A new object is stored only after the service status check. If the transactional insert then fails, the service deletes that object. PostgreSQL and object storage are not one transaction.

With write authority disabled, these three operations do not carry a grant. That legacy path keeps its previous rules: file upload still blocks only the signed-evidence class, and attachment create/finalize do not gain this matrix. Enabling the runtime is a separate decision. Do not widen the matrix without a Controller decision.

Cancel, archive, and ready-for-signing use the same locked recheck when a grant is present. The transaction reads the live status, and ready-for-signing also reads whether a version exists, then applies `AllowOwnershipState` before the status update. A rejected check rolls back the grant spend. A replay of an already spent grant returns the current row and does not apply the status change again. The legacy path without a grant is unchanged. The allowed statuses are not wider.

`DOCUMENT_OWNERSHIP_GATEWAY_TOKEN` and `POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN` are either both empty or both set and distinct from each other and from `INTERNAL_SERVICE_TOKEN`. Both empty keeps the request-time deny path. A missing token, a whitespace-only token, or a collision refuses process startup. Startup errors and HTTP authentication failures do not include credential values. No fallback credential is substituted. The service name remains not a credential.
