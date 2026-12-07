-- CP-02B B1 document create idempotency.
-- One business request is tenant_id + company_id + idempotency_key.
-- The same key with a different request fingerprint is a conflict.
-- A later grant jti does not create a second document.
-- Retention is 30 days and never runs inside the create transaction.

CREATE TABLE documents.document_create_idempotency (
    tenant_id uuid NOT NULL,
    company_id uuid NOT NULL,
    idempotency_key varchar(128) NOT NULL,
    request_fingerprint char(64) NOT NULL,
    document_id uuid NOT NULL,
    jti uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, company_id, idempotency_key),
    UNIQUE (document_id),
    CONSTRAINT document_create_idempotency_fingerprint_hex CHECK (request_fingerprint ~ '^[0-9a-f]{64}$')
);

CREATE INDEX document_create_idempotency_created_at_idx
    ON documents.document_create_idempotency (created_at);

ALTER TABLE documents.document_create_idempotency ENABLE ROW LEVEL SECURITY;
ALTER TABLE documents.document_create_idempotency FORCE ROW LEVEL SECURITY;

CREATE POLICY document_runtime_tenant_isolation ON documents.document_create_idempotency
    FOR ALL
    TO document_runtime
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

REVOKE ALL ON documents.document_create_idempotency FROM PUBLIC;
GRANT INSERT, SELECT ON documents.document_create_idempotency TO document_runtime;

CREATE FUNCTION documents.purge_document_create_idempotency()
RETURNS bigint
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = documents, pg_temp
AS $$
DECLARE
    removed bigint;
BEGIN
    DELETE FROM documents.document_create_idempotency
    WHERE created_at < now() - interval '30 days';
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END;
$$;

REVOKE ALL ON FUNCTION documents.purge_document_create_idempotency() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION documents.purge_document_create_idempotency() TO document_runtime;
