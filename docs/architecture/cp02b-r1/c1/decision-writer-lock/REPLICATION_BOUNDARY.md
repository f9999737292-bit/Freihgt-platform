# Replication boundary

`REPLICATION_CONFIGURATION_STATUS=UNKNOWN`. The repository has no `CREATE PUBLICATION` and no deployed replica definition. `ENABLE_ALWAYS_FINAL_APPROVAL=NO`. The first cut does not mark a trigger `ENABLE ALWAYS`.

The runtime boundary does not depend on that setting. The dedicated login is `NOSUPERUSER`, so it cannot set `session_replication_role`. It is not the table owner, so it cannot `DISABLE TRIGGER`. Replica mode skips ordinary triggers. It does not skip an explicit function call, and it does not grant the login `INSERT`.

A superuser or the table owner remains a trusted migration administrator. Backup and restore run as that administrator. They can load rows without calling the writer function. That is accepted for restore and is not a runtime login capability. If a later replication design copies `transport.transport_execution_pod_requirement_decisions` as rows, the replica apply path is a new contract. It is an activation blocker for any replica that must re-validate decisions. It is not a blocker for the single-primary writer, because no such replica is defined here.

`ENABLE ALWAYS` would fire a trigger during replica apply and during some restore sessions. It still does not stop the table owner. It is not approved. Decision C-005 stays conditional.
