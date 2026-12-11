# DWL-specific shared grant addendum (DRAFT R2)

Publication target: Decision Writer Lock module (separate task; **do not edit PR432 docs here**).  
Status: architecture draft only. `SAVEPOINT_RUNTIME_SAFETY_PROVEN=NO`.  
`C-DWL-032=RUNTIME_PROOF_REQUIRED`. `C-DWL-053=RUNTIME_PROOF_REQUIRED`.

## Marker position (C-DWL-031)

**MARKER_BEFORE_ACTION_LOCK=YES.**

Owner-only transaction marker `INSERT` (current `pg_current_xact_id()` as PK) occurs **before** locking an action. Purpose: deny a second writer call in the same transaction before it can lock another action (J-DWL-MED-002 / C-DWL-031).

Compatibility:

| Step | Rule |
| --- | --- |
| Execution lock | After marker; or already held `FOR UPDATE` from command/guard |
| Revision lock | After execution |
| Action lock | After marker + execution + revision |
| Grant lock | After action |
| Concurrent / repeated writer | Second marker insert same xact_id fails → deny + rollback |
| Marker authority | Marker creation **does not** authorize arbitrary actor |
| `xact_id` alone | **Not** actor authority |
| Advisory lock alone | **Not** actor authority |

## Bidirectional atomic protected-effect contract (C-SDA-MED-003 R2)

Mandatory co-commit / co-rollback tuple in one PostgreSQL transaction:

1. Transaction marker  
2. Scoped grant consumption  
3. Action-bound command idempotency record (when used)  
4. Protected decision  

**Forbidden both ways:**

| Forbidden residue | Rule |
| --- | --- |
| Spent grant without committed protected decision | Deny |
| Protected decision without required committed grant consumption | Deny |

SAVEPOINT or nested rollback **must not** preserve only part of this authorization/effect tuple.

### Cases

| Case | Requirement |
| --- | --- |
| Marker rollback while locks survive | Invalid design — locks and marker share txn; full rollback |
| Lock rollback while marker survives | Invalid — marker rows only for open/committed xact rules; open marker rolls back with txn |
| Spend rollback while decision survives | Forbidden |
| Decision rollback while spend survives | Forbidden |
| Command record rollback alone | Forbidden if decision/spend committed |
| Unknown COMMIT outcome | Client uses command idempotency; no broader grant mint; C-DWL-053 |
| Idempotent replay | Same key returns stored result; does not second-insert decision |
| Whole transaction retry | New txn; full lock order; new marker id; post-lock grant revalidation |

### Future database-enforced boundary (design intent)

Do **not** rely on “application promises not to use SAVEPOINT.” Future enforcement options (not implemented):

- Single SECURITY DEFINER writer entrypoint that performs marker→locks→grant spend→decision without exposing intermediate commits  
- Constraints / triggers that reject decision insert unless matching spend and marker exist in same xact  
- Deny direct decision DML to runtime LOGIN (see privilege matrix)

`SAVEPOINT_RUNTIME_SAFETY_PROVEN=NO` until PostgreSQL tests (C-DWL-032, C-DWL-053, AUTH-016/029).

## Mandatory shipment grant bindings (preserved)

Execution ID, Revision ID, **Action ID**, Operation, Tenant, Company, Actor, Service audience.  
Caller-supplied action ID is a claim. Shipment grant ≠ Billing.

## Idempotency separation (preserved)

Shipment command key; scoped-grant spend; document spend; billing settlement — four stores, not merged. Unique key alone without authorization tuple + request binding is insufficient.
