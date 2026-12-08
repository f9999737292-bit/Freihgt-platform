# CP-02B B1 document write authority

Document Service verifies `WriteAuthorityGrant.v1` with public keys for `bintrans/api-gateway` and `bintrans/shipment-service`. It does not load a private key.

Accepted operations are `document.create`, `document.file.upload`, `document.attachment.create`, `document.attachment.finalize`, `document.ready_for_signing`, `document.cancel`, `document.archive`, `pod.action.intent`, `pod.action.content`, and `pod.action.complete`.

Without both public keys, or without the ledger tables, those writes stay closed. Legacy `/internal/v1/pod-uploads`, signing recovery, signing sessions, attachment signatures, and real signature routes stay closed.

`documents.write_grant_spent.jti` is inserted in the same PostgreSQL transaction as the business row. `documents.document_create_idempotency` keeps one document for `tenant_id + company_id + idempotency_key`. A different fingerprint returns HTTP 409 and rolls the transaction back.

Object storage writes are outside that transaction. A failed database commit deletes the staging object created by that request. That deletion is compensation, not a joint commit. A finalized attachment row is not deleted by the draft cleanup. A crash after the object put and before the database commit is recovered by the existing upload retry, which adopts the object instead of writing a second one.

GRANT-012 is the isolated PostgreSQL replay test. GRANT-018 and GRANT-020 are not claimed: they need the later HTTP POD flow and a live shipment authority. GRANT-019 local effects are the absence of document, version, file, attachment, ledger, idempotency, POD evidence, and object writes on a denied request. Finance and Control Tower effects are not claimed.

## Runtime role

Protected ledger statements run as `document_runtime` through `SET LOCAL ROLE` and `set_config('app.tenant_id', ..., true)` inside the same transaction as the business mutation. `RESET ROLE` runs before later business SQL on that transaction. The role is `NOLOGIN`, `NOSUPERUSER`, and `NOBYPASSRLS`, with `INSERT` and `SELECT` only on the two ledger tables. It has no DML on document, version, file, attachment, or POD tables. The connection pool resets the role and clears `app.tenant_id` on acquire and release. A superuser or `BYPASSRLS` session is rejected, and the write is not performed.

The process default does not load keys, so the HTTP write routes stay on the existing deny middleware. Loading keys also requires a safe database role. Keys alone do not activate an unsafe login. This branch does not enable the path on staging or production.

## Replay

A repeated `jti` matches the stored issuer, audience, operation, tenant, company, subject, request hash, resource type, resource id, expiration, and the resource-binding fingerprint. `resource_id` NULL matches only another NULL. Any mismatch is a conflict and does not commit another business row.

## Write entrypoints

`PROTECTED_WRITE_ENTRYPOINT`: `DocumentService.Create`, `AddFile`, `ReadyForSigning`, `Cancel`, `Archive`; `AttachmentService.Create` and `Finalize`; `PODActionEvidenceService.CreateUploadIntent`, `UploadContent`, and `CompleteUpload`; and the repository methods those calls reach. When the process has loaded write-authority keys, `main` calls `RequireVerifiedWrites`. A protected call without a verified grant returns forbidden and does not write. There is no request flag that turns this off.

`LEGACY_INTERNAL_OPERATION`:

- `DocumentService.CreateVersion`. Caller: `DocumentHandler.CreateVersion`. The versions route stays on `denyWrite`.
- `SigningService` session and signature methods. Caller: the signing handlers. Those routes stay denied, including signing recovery.
- Attachment signature methods other than create and finalize. Caller: the signature handlers. Those routes stay denied.
- `PODUploadService` create, content, and complete. Caller: `PODUploadHandler`. The legacy `/internal/v1/pod-uploads` route stays denied. When protected writes are armed, its call into `DocumentService.Create` is also denied.
- Repository writes that are not marked protected. Callers: the legacy service methods above and existing tests. A marked protected call without a grant is denied before it uses a pooled connection.

`AUTHORIZED_MAINTENANCE_OPERATION`: `documents.purge_expired_write_grants` and `documents.purge_document_create_idempotency`. Caller: `writegrant.RunRetention`, which must pass the same runtime-role gate. The functions are `SECURITY DEFINER` with a pinned search path, `EXECUTE` is granted only to `document_runtime`, and each deletes only rows past its retention window. `document_runtime` cannot `DELETE` the tables directly.

`GET /internal/v1/pod-action-evidence/{operatingTenantId}/{executionId}/{executionActionId}` is unchanged. It stays on the shipment-service caller token and is not a grant write.
