DROP FUNCTION IF EXISTS documents.purge_expired_write_grants();

DROP TABLE IF EXISTS documents.write_grant_spent;

DO $revoke$
BEGIN
    IF to_regclass('documents.document_create_idempotency') IS NOT NULL THEN
        REVOKE ALL ON documents.document_create_idempotency FROM document_runtime;
    END IF;
END
$revoke$;

DO $roles$
DECLARE
    role_comment text;
BEGIN
    SELECT shobj_description(role_row.oid, 'pg_authid')
      INTO role_comment
      FROM pg_roles AS role_row
     WHERE role_row.rolname = 'document_runtime';
    IF role_comment = 'cp02b-b1-document-write-authority' THEN
        REVOKE ALL ON SCHEMA documents FROM document_runtime;
        DROP ROLE document_runtime;
    END IF;
END
$roles$;
