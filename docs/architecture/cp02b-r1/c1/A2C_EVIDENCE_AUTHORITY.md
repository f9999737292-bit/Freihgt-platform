# A2C POD evidence authority

Migration `000108_pod_completed_delivery_evidence_authority` installs `transport.pod_completed_delivery_evidence_exists`. The SQL body is `podauthority.EvidenceFunctionSQL`. The Go constant and the migration file are the same statement.

## Topology

`infrastructure/docker-compose/docker-compose.yml` runs one `postgres:16` service. `shipment-service` and `document-service` use the same `DATABASE_URL` (`freight_platform`). Schemas `transport` and `documents` are migrated into that database. The confirm transaction and the shipment status transaction can call this function. They must not call document-service HTTP and they must not open a second pool connection.

`shipment_runtime` is `NOLOGIN`. `000105` grants it `USAGE` on schema `documents`, `SELECT` on `documents.documents`, and `SELECT` on `transport.transport_execution_pod_requirement_decisions`. It does not grant `SELECT` on `documents.pod_delivery_action_evidence`. `000108` does not add that grant and does not grant `SELECT` on schema `documents`.

## Trusted tenant

The function is `VOLATILE SECURITY DEFINER` with `search_path = pg_catalog`. `SECURITY DEFINER` is required so `shipment_runtime` can learn that completed evidence exists without receiving `SELECT` on the evidence tables.

The trusted operating tenant is `operating_tenant_id` of the `transport.transport_executions` row whose `xmax` equals `pg_current_xact_id_if_assigned()`. `SELECT ... FOR UPDATE` in the current transaction sets that `xmax`. `p_operating_tenant_id` must equal that row. Evidence filters use the row's tenant. A call with no matching lock returns false. A forged tenant parameter returns false. The function does not read `current_setting`, `app.tenant_id`, or `pg_locks`. Granted row locks are not stored in `pg_locks`, so a `pg_locks.mode = 'ForUpdate'` predicate cannot see the caller's lock.

This closes the untrusted-request oracle: an `EXECUTE`-only caller cannot ask about an execution this transaction has not locked or updated, and a custom GUC cannot replace that lock. `FOR SHARE` also sets `xmax`. The only role granted `EXECUTE` is `shipment_runtime`, which already has `UPDATE` on executions from `000103`, so the caller that can execute the function can take `FOR UPDATE`.

It does not close a compromised `shipment_runtime` principal. `000103` already grants that role `SELECT, INSERT, UPDATE` on `transport.transport_executions`, and those tables have no row security policy. A principal that can update executions can lock another tenant's row and then call the function. `000108` does not revoke `000103` and does not treat that principal as an untrusted request. The financial guard uses the same function and does not add tenant isolation for that principal.

Inside the function, `current_user` is the owner and `session_user` stays the login user. The application connects as the database user and may `SET ROLE shipment_runtime`, so the function does not require `session_user = shipment_runtime`. The owner is the migration role. Do not `ALTER OWNER` to `shipment_runtime`.

## Document semantics

A true result requires all of the following, in addition to the lock and the live `DELIVERY` action on the current `ACTIVE` revision with membership other than `SUPERSEDED`:

- `documents.documents.id = evidence.document_id`
- `documents.documents.tenant_id = evidence.document_tenant_id`
- `document_type = 'POD'`
- `deleted_at IS NULL`
- `document_status` is not `CANCELLED`, `ARCHIVED`, or `REJECTED`
- `related_entity_type = 'SHIPMENT'` and `related_entity_id = evidence.shipment_id`
- the upload intent status is `completed` and its pins equal the evidence row
- `document_versions.id = evidence.document_version_id` and that version belongs to the document
- `document_files.id = evidence.document_file_id` and that file belongs to the document and the version

`DRAFT` remains valid. Document-service `CompleteIntent` inserts the POD document as `DRAFT`. A foreign-tenant document, a non-POD document, a cancelled document, a document related to another shipment, a pending intent, or a legacy upload intent is not evidence. One evidence row does not cover another action or cargo.

The evidence table has no `revision_id` and no action version. The function re-checks the live action against the execution's current `ACTIVE` revision. Action version stays a grant pin on the C1 proof path.

## Privilege matrix

| Role | Object | Privilege |
| --- | --- | --- |
| migration owner | function and the tables it reads | owner; `SECURITY DEFINER` reads as this role |
| `PUBLIC` | function | `EXECUTE` revoked |
| `shipment_runtime` | function | `EXECUTE` only |
| `shipment_runtime` | `documents.pod_delivery_action_evidence` | no `SELECT`, `INSERT`, `UPDATE`, or `DELETE` |
| `shipment_runtime` | `documents.pod_delivery_action_upload_intent` | no `SELECT`, `INSERT`, `UPDATE`, or `DELETE` |
| billing-register runtime | function and evidence tables | no `EXECUTE` and no `SELECT` from this migration |
| document-service runtime | evidence tables | unchanged writer; not granted by this migration |

Until this function and grant exist, `CommandEvidenceAuthority` fails closed. The protected-flow flag stays default false, so legacy confirms and legacy status updates do not call it.

## Billing authority

`billing-register-service` does not receive `EXECUTE` or `SELECT`. It should read the shipment status only after shipment-service has applied this guard. A database grant for a billing role needs a separate Controller GO. Finance runtime is unchanged.

## Fixture limit

Shipment-service integration tests install this function in an isolated database. That fixture is not production activation. `transport.delivery_disposition_cases` is migration `000093` and is outside the command harness, so `AUTHORIZE_RETURN` is not executed there. The PostgreSQL return check is a completed evidence row bound to the other cargo: it does not complete the original DELIVERY action.
