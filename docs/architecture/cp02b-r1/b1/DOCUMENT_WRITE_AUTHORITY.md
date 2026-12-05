# CP-02B B1 document write authority

Document Service verifies `WriteAuthorityGrant.v1` with public keys for `bintrans/api-gateway` and `bintrans/shipment-service`. It does not load a private key.

Accepted operations are `document.create`, `document.file.upload`, `document.attachment.create`, `document.attachment.finalize`, `document.ready_for_signing`, `document.cancel`, `document.archive`, `pod.action.intent`, `pod.action.content`, and `pod.action.complete`.

Without both public keys, or without the ledger tables, those writes stay closed. Legacy `/internal/v1/pod-uploads`, signing recovery, signing sessions, attachment signatures, and real signature routes stay closed.

`documents.write_grant_spent.jti` is inserted in the same PostgreSQL transaction as the business row. `documents.document_create_idempotency` keeps one document for `tenant_id + company_id + idempotency_key`. A different fingerprint returns HTTP 409 and rolls the transaction back.

Object storage writes are outside that transaction. A failed database commit deletes the staging object created by that request. That deletion is compensation, not a joint commit. A finalized attachment row is not deleted by the draft cleanup. A crash after the object put and before the database commit is recovered by the existing upload retry, which adopts the object instead of writing a second one.

GRANT-012 is the isolated PostgreSQL replay test. GRANT-018 and GRANT-020 are not claimed: they need the later HTTP POD flow and a live shipment authority.
