# Dedicated shipment login

Proposal only. No role, password, `DATABASE_URL`, or grant is created.

## What exists

`shipment_runtime` is `NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS` (`000103` lines 31–32 and 46–48). It cannot be the process identity. `000103` lines 7–8 and `000104` lines 6–8 say the shared `freight` login remains until a later role split. The activation gate already treats `current_user = 'freight'` and table ownership by `current_user` as a bypass (`transport_execution_activation.go` lines 121–128).

`shipment_runtime` has `SELECT, INSERT, UPDATE` on executions (`000103` line 1225) and on actions (`000104` line 21), and `SELECT` only on the decision table (`000105` line 58). Those grants are not row-scoped. There is no policy on executions or decisions. A compromised `shipment_runtime` can name another tenant's execution. That limitation stays. The new login does not add a broader grant to remove it.

`shipment_runtime` is not sufficient as the application login, because it is `NOLOGIN`. It is also not sufficient as the only control, because the process still connects as `freight`.

## Proposed identity

A later role, name not chosen here:

- `LOGIN`
- `NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS`
- not a member of `freight`, `freight_migrations`, `shipment_runtime`, `document_runtime`, or `company_runtime`
- no `ADMIN` option on any role
- not the owner of `transport.transport_executions`, `transport.transport_execution_revisions`, `transport.transport_execution_actions`, or `transport.transport_execution_pod_requirement_decisions`

Consequences that follow from those attributes, without new privileges:

- `SET ROLE freight` and `SET ROLE freight_migrations` fail, because there is no membership.
- `ALTER TABLE` and `DISABLE TRIGGER` fail, because the login is not the owner.
- `SET session_replication_role` fails, because the login is not a superuser.
- Direct `INSERT`, `UPDATE`, and `DELETE` on the decision table fail, because those verbs are not granted. `EXECUTE` on `transport.insert_pod_requirement_decision` is the writer path.

## Legacy behavior

The login needs the statements the shipment binary already runs. The later implementation copies the existing `shipment_runtime` grants that those statements use. It does not grant `INSERT` on the decision table. It does not grant the billing evidence function. It does not inherit from `freight`. Cutover of `DATABASE_URL` is a separate deployment task and is out of this freeze.

`C-DWL-045` is the future proof that the authorized legacy statements still succeed and that the new denials hold. It is not run here.
