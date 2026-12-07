# Dedicated identity and privilege matrix (future)

**DOCS ONLY.** No roles or credentials are created in this stage.  
Controller gate: `AUTH-C005` dedicated Billing/Shipment/Outbox identities required.  
`IMPLEMENTATION_AUTHORIZED=NO`.

| Identity | LOGIN | Memberships (min) | Minimum privileges | Forbidden | Credential isolation | Pool boundary | Process isolation |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Shipment runtime login | LOGIN | app runtime group only | CONNECT; EXECUTE on Decision Writer entrypoints; SELECT needed tables; **no** grant INSERT/UPDATE/DELETE | SUPERUSER; BYPASSRLS; CREATE; broad DML; SET ROLE to issuer | Dedicated secret | Shipment pool only | Shipment process |
| Billing runtime login | LOGIN | billing runtime | CONNECT; EXECUTE on approved Billing family fns after residual close; SELECT scoped | Cross-schema blanket SELECT; EXECUTE on unrestricted definers; grant mint | Dedicated secret | Billing API pool | Billing API process |
| Billing outbox worker login | LOGIN | outbox worker | Outbox tables + approved apply ops | Human write profiles; financial mint; shared freight fallback | Dedicated secret | Outbox pool **only** | Outbox worker process |
| Document runtime identity | LOGIN | document runtime | Document schema ops + spend ledger as today | Grant issuer DML; Billing/Shipment writers | Dedicated secret | Document pool | Document process |
| Grant issuer identity | LOGIN or controlled path | issuer | INSERT grants; revoke flag | Runtime consumer membership; unrestricted data DML | Highest isolation | Issuer-only pool / path | Issuer service |
| Restricted writer owner | NOLOGIN | owns Decision Writer SECURITY DEFINER | Own functions | LOGIN from apps | N/A (NOLOGIN) | N/A | Migration-owned |
| Restricted billing authority owner | NOLOGIN | owns Billing authority objects | Own functions | LOGIN from apps; broad GRANT EXECUTE to public | N/A | N/A | Migration-owned |
| Migration owner | LOGIN (admin) | migrator | DDL in controlled windows | Runtime use; day-to-day app pools | Break-glass | Admin only | Ops |

## Hard rules

- **No shared freight fallback** login for protected ops.
- **No unauthorized SET ROLE** from runtime consumers to issuer or owner roles.
- Outbox worker ≠ Billing runtime ≠ Document runtime ≠ Shipment runtime.
- Compromised restricted function **owner** is a separate trust tier; not mitigated by app grants alone.
- Superuser/migration admin is outside the promise boundary of this model.

## Mapping to Agent G

- Dedicated Billing Authority Owner (NOLOGIN).
- Separate Outbox Worker Login + process isolation.
- Do not issue broad EXECUTE grants; map Q-XS families to minimized entrypoints under authority profiles.
