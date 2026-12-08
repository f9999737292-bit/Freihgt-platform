# Command key compatibility

The existing table is `transport.transport_execution_commands` (`infrastructure/migrations/000089_tms_transport_execution_commands_v0_1b.up.sql` lines 9–18).

| Fact | Source |
| --- | --- |
| Owner of the write | shipment-service command paths. Successor inserts a row in `transport_execution_successor_repository.go` lines 102–107 |
| Uniqueness | `(operating_tenant_id, idempotency_key)` only. `command_name` and `execution_id` are not in the key |
| Key length | 1 to 128 characters |
| Payload binding | `request_sha256` is a column. It is not part of the unique key |
| Tenant binding | `operating_tenant_id` is part of the key |
| Action binding | none. The table has no `action_id` |

The shipment command paths treat a repeated key with the same digest as a replay and a repeated key with a different digest as a conflict. That behavior is application code around the unique key. The table itself only rejects a duplicate key. It does not compare the hash.

Using that table for a decision does not make decision writes idempotent by itself. Nothing in the current command writer inserts a POD requirement decision. A decision replay exists only if the future function inserts the command row, stores the decision id in `result_json`, and compares `request_sha256` before inserting. Those steps are not present.

`DESIGN_GAP=ACTION_BINDING`. Two decisions for two actions in two transactions can share neither a unique action key nor a command name in the constraint. A key that is only unique per tenant can collide with a delivery-confirm key. The function must reject a key that already belongs to another `command_name` or another hash. That check is application logic on top of the existing constraint. A unique key of `(operating_tenant_id, execution_action_id)` for decisions is not in the schema. Adding one would be new storage and is not authorized. Until a later Controller decision chooses either a namespaced key convention or new storage, the command table is a compatible place to store a replay and is not a complete decision idempotency contract.

Identical replay, once the function exists: same tenant, same key, same hash, return `result_json`, no second decision. Different payload: same key, different hash, roll back. Stale expected version: after the action lock, the max version differs, roll back, including the command insert. Those rules are specified. They are not implemented.
