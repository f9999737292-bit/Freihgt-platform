DROP FUNCTION IF EXISTS documents.purge_expired_write_grants();

DROP TABLE IF EXISTS documents.write_grant_spent;

DO $roles$
DECLARE
    role_comment text;
    member_name text;
BEGIN
    SELECT shobj_description(role_row.oid, 'pg_authid')
      INTO role_comment
      FROM pg_roles AS role_row
     WHERE role_row.rolname = 'document_runtime';
    IF role_comment IS DISTINCT FROM 'cp02b-b1-document-write-authority' THEN
        RETURN;
    END IF;
    IF to_regclass('documents.document_create_idempotency') IS NOT NULL THEN
        REVOKE ALL ON documents.document_create_idempotency FROM document_runtime;
    END IF;
    -- Membership only. Other roles are not dropped.
    FOR member_name IN
        SELECT member_role.rolname
          FROM pg_auth_members AS membership
          JOIN pg_roles AS granted_role ON granted_role.oid = membership.roleid
          JOIN pg_roles AS member_role ON member_role.oid = membership.member
         WHERE granted_role.rolname = 'document_runtime'
    LOOP
        EXECUTE format('REVOKE document_runtime FROM %I', member_name);
    END LOOP;
    REVOKE ALL ON SCHEMA documents FROM document_runtime;
    DROP ROLE document_runtime;
END
$roles$;
