-- CP-02B B1 replay ledger. jti is spent in the same transaction as the
-- business mutation. Rows stay until expires_at plus 24 hours.
-- document_runtime is NOLOGIN, NOSUPERUSER, and NOBYPASSRLS.
-- It receives INSERT and SELECT on this ledger only.
-- It does not receive business-table DML. Protected statements switch
-- with SET LOCAL ROLE inside the transaction, then RESET ROLE.
-- A superuser or BYPASSRLS session is rejected by the service.
-- This migration does not grant the role to PUBLIC and does not grant
-- the shared login a bypass of row security.

DO $roles$
BEGIN
    BEGIN
        CREATE ROLE document_runtime NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
        COMMENT ON ROLE document_runtime IS 'cp02b-b1-document-write-authority';
    EXCEPTION
        WHEN unique_violation OR duplicate_object THEN
            NULL;
    END;
END
$roles$;

CREATE TABLE documents.write_grant_spent (
    jti uuid PRIMARY KEY,
    iss text NOT NULL,
    aud text NOT NULL,
    operation text NOT NULL,
    tenant_id uuid NOT NULL,
    company_id uuid NOT NULL,
    subject_id uuid NOT NULL,
    request_binding_hash char(64) NOT NULL,
    resource_binding_hash char(64) NOT NULL,
    resource_type text NOT NULL,
    resource_id uuid NULL,
    spent_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    CONSTRAINT write_grant_spent_hash_hex CHECK (request_binding_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT write_grant_spent_binding_hex CHECK (resource_binding_hash ~ '^[0-9a-f]{64}$')
);

CREATE INDEX write_grant_spent_tenant_spent_at_idx
    ON documents.write_grant_spent (tenant_id, spent_at);

CREATE INDEX write_grant_spent_expires_at_idx
    ON documents.write_grant_spent (expires_at);

ALTER TABLE documents.write_grant_spent ENABLE ROW LEVEL SECURITY;
ALTER TABLE documents.write_grant_spent FORCE ROW LEVEL SECURITY;

CREATE POLICY document_runtime_tenant_isolation ON documents.write_grant_spent
    FOR ALL
    TO document_runtime
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

REVOKE ALL ON documents.write_grant_spent FROM PUBLIC;
GRANT USAGE ON SCHEMA documents TO document_runtime;
GRANT INSERT, SELECT ON documents.write_grant_spent TO document_runtime;

CREATE FUNCTION documents.purge_expired_write_grants()
RETURNS bigint
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = documents, pg_temp
AS $$
DECLARE
    removed bigint;
BEGIN
    DELETE FROM documents.write_grant_spent
    WHERE expires_at < now() - interval '24 hours';
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END;
$$;

REVOKE ALL ON FUNCTION documents.purge_expired_write_grants() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION documents.purge_expired_write_grants() TO document_runtime;
