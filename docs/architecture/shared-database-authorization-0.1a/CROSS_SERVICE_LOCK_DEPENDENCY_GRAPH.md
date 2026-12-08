# Cross-service lock dependency graph (design R2)

`GLOBAL_LOCK_ORDER_ACCEPTED=NO_PENDING_C_G_J`  
Addresses C-SDA-MED-001, G-SDA-MED-004, **C-SDA-MED-005**, evidence/grant revocation, cleanup.  
Source contract restored from main `GLOBAL_TRANSACTION_LOCK_ORDER.md` (PR432 lineage). Not runtime-proven.

## Distinctions

| Concept | Meaning |
| --- | --- |
| Lock acquisition | Takes a row lock |
| Fresh read | Re-reads server-owned row; not itself a lock |
| Grant validation / consumption | After required domain locks |
| Post-lock authorization | After **last required domain lock** for that operation |

## Authority segment (shared)

1. `transport.transport_executions` sorted by id — reader `FOR SHARE`; writer may already hold `FOR UPDATE`
2. `transport.transport_execution_revisions` sorted by id — `FOR SHARE`
3. `transport.transport_execution_actions` sorted by id — reader `FOR SHARE`; writer `FOR NO KEY UPDATE`

## Shipment decision writer (proposed)

```
Marker INSERT (owner-only; before action lock — C-DWL-031)
  → Execution (FOR SHARE or held FOR UPDATE)
  → Revision FOR SHARE
  → Action FOR NO KEY UPDATE
  → Grant row lock (consume mode)
  → Fresh grant read (expiry/revocation/bindings)
  → Grant consumption + command idempotency + Decision INSERT (same txn)
```

**Status:** PROPOSED; not finally accepted.

## Billing paths

### Known register (close / add-item / known include)

```
(1) Register FOR UPDATE
(2) Items FOR UPDATE (ids ascending) when required
(3–5) Authority segment FOR SHARE
(6) Decision fresh read (no lock on old decision)
(7–9) Documents / intents / evidence FOR SHARE
(10) Grant validation (+ lock if consuming)
(11) Financial / register mutation
```

**REGISTER_FIRST_RULE:** When register id is known at start → register (and items) **before** execution locks.

### Create-settlement

No register. Starts at authority segment (3). Must never lock a register.

### Include-in-register paths (C-SDA-MED-005)

| Path | Rule |
| --- | --- |
| KNOWN_REGISTER_PATH | Register (+ items) first, then authority segment … grant … mutation |
| NEW_REGISTER_PATH | Authority segment + fresh decision first, then **insert new** register only |
| CONCURRENT_REGISTER_CREATION_PATH / REGISTER_CONFLICT_PATH | If insert conflicts with existing register: **full ROLLBACK**; **retry in a new transaction** that locks that register id **first**, then full order. **Do not** `UPDATE` the existing register in the txn that already holds execution locks |
| ON CONFLICT UPDATE | **Not** automatically safe after execution lock |

#### Conflict detection safety

| Concern | Status |
| --- | --- |
| Waiting on unique index / register row during conflict detection while holding execution | Can form a cycle with close **before** rollback completes |
| Safe conflict detection without holding opposing locks | **Not fully specified** → `DESIGN_BLOCKER` remains for conflict-detection mechanism |
| REGISTER_CONFLICT_DETECTION_SAFETY | `DESIGN_BLOCKER_EXPLICIT` until C/G accept a non-locking probe or always-new-txn retry after any conflict wait |
| INCLUDE_IN_REGISTER_VS_CLOSE_CYCLE_STATUS | `DOCUMENTED_PENDING_ACCEPTANCE` — remediated by register-first retry rule; not proven |

## Revocation paths

| Path | Lock order |
| --- | --- |
| GRANT_ONLY_REVOCATION | Grant row lock; must **not** take execution before grant **unless** also touching domain rows that require authority segment first |
| EVIDENCE_ONLY_REVOCATION | Evidence `FOR NO KEY UPDATE` (or DWL B3 event append locks); documents/intents as required; **no** grant required |
| COMBINED_EVIDENCE_AND_GRANT_REVOCATION | Domain locks if needed → **Evidence before Grant** → revoke/append |

**Forbidden:** Grant lock → Evidence lock when that conflicts with billing domain-lock-first (I4).

| Event | Distinct? |
| --- | --- |
| Grant expiry | Time check; not evidence event |
| Grant revocation | `revoked_at` / revoke path |
| Evidence revocation | Append-only evidence revocation event (DWL B3) |
| Decision supersession | New decision / membership SUPERSEDED — not grant revoke |

`revoked_at` on grant **does not** replace append-only evidence revocation.

### Lock modes / FK (design)

- Evidence revoke: prefer `FOR NO KEY UPDATE` on evidence row; FK parents as required for append-only event insert
- Grant revoke: `FOR UPDATE` on grant row when flipping revoke flag
- Runtime tests required: concurrent evidence revoke vs billing grant-after-evidence; grant-first revoke must fail closed or be impossible by entrypoint order

## Cleanup lock contract

| Item | Rule |
| --- | --- |
| Cleanup worker identity | Dedicated cleanup LOGIN (future); **not** runtime writers; **not** freight fallback |
| Expired grant cleanup | Deterministic order by `(expires_at, grant_id)`; lock grant rows `FOR UPDATE SKIP LOCKED`; never delete rows still referenced by in-flight auth |
| Consumed grant retention | Retain per policy; cleanup must not remove spend needed for replay proofs within retention |
| Transaction marker cleanup | Only committed historical markers past retention; never active txn markers |
| Idempotency record retention | Per-store retention; cleanup must not break replay guarantees |
| Revocation retention | Evidence revoke events retained per DWL; grant revoke history retained |
| Batch size | Bounded; ascending key order |
| vs active ops | Must not invert grant/evidence/register/execution orders of active writers |
| Runtime activation | **FORBIDDEN** until this cleanup contract is separately accepted |

`CLEANUP_VS_ACTIVE_OPERATION`: DESIGN specified; not accepted; not activatable.

## I1–I5 reanalysis (R2)

| ID | Cycle if violated | Design response |
| --- | --- | --- |
| I1 | execution↔grant | Domain/execution before grant |
| I2 | grant↔register | Register before grant when register known |
| I3 | action↔execution | Never action before execution; grant not between them |
| I4 | evidence↔grant | Evidence before grant on combined/billing paths |
| I5 | dual FOR UPDATE grant with opposite domain order | Single documented order |

Additional: INCLUDE_IN_REGISTER_VS_CLOSE; CLEANUP_VS_ACTIVE_OPERATION; MARKER_SAVEPOINT_VS_REPEATED_WRITER (see DWL addendum).

## Remaining cycles / blockers

1. Include-in-register conflict-detection wait while holding execution — **DESIGN_BLOCKER** until probe/retry accepted  
2. Global order not accepted — pending C/G/J  
3. Cleanup not accepted for activation  
4. Runtime proofs for I1–I5 / register retry not executed  
