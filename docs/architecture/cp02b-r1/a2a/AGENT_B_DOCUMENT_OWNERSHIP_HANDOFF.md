# Agent B handoff — Document Resource Authority (post A2A)

Gateway A2A is merged with Write Authority runtime **default disabled**.  
`document.create` uses shipment parent proof. The six non-create document operations remain **fail-closed** on `UnavailableDocumentAuthority` until Agent B ships ownership proof and gateway wires a client.

Final HTTP contract must be agreed with Agent B. The shapes below are the gateway-side requirements.

## Gateway interface (current, do not break)

```go
type DocumentResourceAuthority interface {
	ProveDocumentWrite(ctx context.Context, tenantID, companyID, documentID string, attachmentID *string) error
}
```

Errors already mapped by gateway issuer:

| Error | HTTP behaviour |
| --- | --- |
| `ErrDocumentResourceAuthorityUnavailable` | dependency unavailable (fail closed) |
| any other non-nil | forbidden (resource authority denied) |

Gateway must not treat shipment parent proof as authority for non-create ops.

## Operations that require document-resource proof

| Operation | Resource | Attachment required |
| --- | --- | --- |
| `document.file.upload` | existing document | no |
| `document.attachment.create` | existing document | no |
| `document.attachment.finalize` | existing document + attachment | yes |
| `document.ready_for_signing` | existing document | no |
| `document.cancel` | existing document | no |
| `document.archive` | existing document | no |

`document.create` stays on shipment parent proof only (C1). Do not reuse document ownership for create-parent.

## Proposed document-service endpoint (to finalize with B)

`GET /internal/v1/documents/{documentId}/write-authority`

Query:

| Param | Required | Notes |
| --- | --- | --- |
| `company_id` | yes | must match owner / authorized company on the document |
| `operation` | yes | one of the six non-create operations above |
| `attachment_id` | when operation is `document.attachment.finalize` | must belong to `{documentId}` |

Headers (trusted caller only):

| Header | Source |
| --- | --- |
| `X-Internal-Service-Token` | configured gateway internal token |
| `X-Tenant-ID` | verified JWT tenant (document tenant) |

Do not accept client-supplied `X-User-ID` / `X-Company-ID` as authority. Existence of a document or company elsewhere is not authority.

## Expected 200 body (minimum)

```json
{
  "document_id": "uuid",
  "tenant_id": "uuid",
  "owner_company_id": "uuid",
  "document_status": "DRAFT",
  "attachment_id": "uuid-or-null",
  "authority": "document_write",
  "operation": "document.cancel"
}
```

Gateway validation (fail closed):

- response `document_id` / `tenant_id` / `owner_company_id` match requested values;
- when `attachment_id` was requested, response attachment matches and belongs to the document;
- `operation` matches the requested operation (no cross-operation reuse);
- `authority` is a document-write fact (not `parent_shipment`);
- cancelled / deleted / archived-beyond-policy documents deny as required by B1 product rules.

## Expected HTTP errors

| Condition | HTTP | Gateway mapping |
| --- | --- | --- |
| missing/wrong internal token | 401 | unavailable |
| malformed UUID / missing params | 400 | denied |
| unknown document, foreign tenant/company, wrong attachment, op mismatch | 403 | denied |
| contradictory binding | 409 | denied |
| store / service outage | 503 | unavailable |

Redirects off the configured document-service origin must reject and must not forward credentials.

## Operation-specific resource binding (issuer already pins)

Gateway already binds before Issue:

- document ops → `document_id` (+ company)
- finalize → `document_id` + `attachment_id` (+ company)
- request binding hash includes method/path/idempotency/body

B’s proof must confirm the same server-owned resource facts; it must not mint grants or return private keys.

## Out of scope for this handoff

- shared `writeauthority` API changes
- enabling `WRITE_AUTHORITY_ENABLED` in existing environments
- public grant mint API
- transport-flow / POD E2E (later A2)

## Suggested next stage

1. Agent B implements document ownership proof endpoint + tests.  
2. Agent A (or joint A2B) replaces `UnavailableDocumentAuthority` with a redirect-safe DocumentAuthorityClient wired only behind the existing disabled-by-default issuer flag.
