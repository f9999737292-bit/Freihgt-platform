# Cross-service lock dependency graph (design R3)

`GLOBAL_LOCK_ORDER_ACCEPTED=NO`
Addresses C-SDA-MED-001, G-SDA-MED-004, **C-SDA-MED-005 (Alternative A)**, **G-SDA-MED-006**, evidence/grant revocation, cleanup.
Source contract lineage: main `GLOBAL_TRANSACTION_LOCK_ORDER.md` (PR432) + Controller R3 Alternative A. Not runtime-proven.

## Distinctions

| Concept | Meaning |
| --- | --- |
| Lock acquisition | Takes a row lock |
| Fresh read | Re-reads server-owned row; not itself a lock |
| Grant validation / consumption | After required domain locks |
| Post-lock authorization | After **last required domain lock** for that operation |
| Unique-index conflict wait | Can wait like a lock; must not occur while holding execution if that creates include↔close cycles |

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
  → Fresh grant read (expiry/revocation/bindings) using clock_timestamp()
  → Grant consumption + command idempotency + Decision INSERT (same txn)
```

**Status:** PROPOSED; not finally accepted.

## Billing — known-register sequence (preserved)

Candidate Billing sequence when register id is already known (close / add-item / known include).
**Not** declared globally accepted.

```
(1) Register FOR UPDATE
(2) Item rows FOR UPDATE (ids ascending) when required
(3) Execution FOR SHARE (authority segment)
(4) Revision FOR SHARE
(5) Action FOR SHARE / FOR NO KEY UPDATE as path requires
(6) Fresh decision read (no lock on old decision)
(7–9) Documents / intents / evidence FOR SHARE (evidence before grant on combined paths)
(10) Scoped grant lock (consume) + post-lock authorization validation
(11) Grant consume
(12) Financial mutation
(13) Commit
```

**REGISTER_FIRST_RULE:** When register is known → register (and items) **before** execution locks.

### Create-settlement

No register. Starts at authority segment. Must never lock a register.

---

## Include-in-register — Controller Alternative A (C-SDA-MED-005 + G-SDA-MED-006)

**Canonical register natural key:** `(tenant_id, register_number)`
Source: `infrastructure/migrations/000006_create_billing_tables.up.sql` → `uq_billing_register_number`.
**No** schema change, **no** reservation table, **no** advisory lock namespace in this architecture task.

### Authority-first NEW_REGISTER_PATH — REMOVED

Do **not** take execution (authority segment) locks before resolving/inserting the register by natural key. That former path is superseded by Alternative A.

### Alternative A — unified required sequence (G-SDA-LOW-003)

`BEGIN` is implied. **Single order** (supersedes prior ambiguous steps 6–8):

1. Resolve or create register by canonical natural key `(tenant_id, register_number)` — **before** any execution locks.
2. Resolve unique-index conflict on that key **before** execution locks (any wait must complete here).
3. Acquire register `FOR UPDATE`.
4. Revalidate register **tenant** and **company** ownership (see below).
5. Revalidate applicable **register lifecycle** predicates (see below).
6. Acquire required register **item** locks (`FOR UPDATE`, deterministic id order).
7. Continue **execution authority segment** (execution → revision → action) + fresh decision read + documents/intents/evidence as the known-register path requires.
8. Validate and consume scoped grant (post-lock; `clock_timestamp()`).
9. Apply protected financial mutation.
10. `COMMIT`.

**Ordering rule:** company + lifecycle validation (steps 4–5) occur **before** register item locks (6) and execution locks (7).
Do not interleave item/execution locks before those validations.

### Company-match deny (G-SDA-MED-006)

Register number equality does **not** prove company equality.

After step 3 (register row lock), verify against **server-loaded, tenant-bound settlement party evidence**:

| Check | Rule |
| --- | --- |
| `tenant_id` | Must match validated settlement tenant |
| `customer_company_id` | Must match validated settlement customer |
| `contractor_company_id` | Must match validated settlement contractor |
| On mismatch | **Deny**; no item insertion; no financial mutation; no grant consumption residue; **no** company reassignment |
| Caller-provided register number | **Not** authority |

Unique key `(tenant_id, register_number)` is **not** changed in this task.

### Register lifecycle predicates (repository-exact; include-item path)

Source statuses (CHECK + domain):
`DRAFT`, `CALCULATED`, `UNDER_REVIEW`, `APPROVED`, `CLOSING_DOCUMENTS_CREATED`, `SENT_TO_EDO`, `SIGNED_BY_COUNTERPARTY`, `PAID`, `CLOSED`, `CANCELLED`
(`infrastructure/migrations/000006_create_billing_tables.up.sql` `chk_billing_register_status`; `services/billing-register-service/internal/domain/billing_register.go`).

**Applicable predicate for adding/including an item** (existing domain):
`ValidateAddItemRegisterStatus` — status must be **`DRAFT` or `CALCULATED`** only.
Do **not** invent unsupported lifecycle states. Other operations keep their existing domain validators (approve/close/paid/etc.) and are out of this include-item sequence unless that op’s own path applies.

On lifecycle denial: same deny effects as company mismatch (no item / no mutation / no spend residue / no reassignment).

### Authority denial after INSERT

If a new register was `INSERT`ed in this transaction and company, lifecycle, or later authority validation denies: **`ROLLBACK` the entire transaction**.
**No** committed orphan register.
Do **not** rely on rollback-and-retry **after** an already unsafe conflict wait (execution held) as the primary safety mechanism.

### Unique conflict / ON CONFLICT

| Rule | Status |
| --- | --- |
| Unique-index wait before execution | **Required** by Alternative A |
| `ON CONFLICT DO NOTHING` eliminates unique waits | **FALSE** — must not be relied on |
| `ON CONFLICT UPDATE` after execution | **Forbidden** as safety mechanism |
| Whole-transaction retry on `SQLSTATE 40P01` | **Required** where deadlock occurs; **not** proof of deadlock prevention |
| Safe probe without lock | Not required under Alternative A primary path |

`REGISTER_CONFLICT_DETECTION_SAFETY`: Alternative A + unified step order (G-SDA-LOW-003). Runtime unproven (`PG-R3-01..06` PROPOSED_NOT_RUN).

`INCLUDE_IN_REGISTER_VS_CLOSE_CYCLE_STATUS`: C/G R3 accepted with gates; documentation finalized R3.1; runtime unproven.

---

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

## I1–I5 reanalysis

| ID | Cycle if violated | Design response |
| --- | --- | --- |
| I1 | execution↔grant | Domain/execution before grant |
| I2 | grant↔register | Register before grant when register involved |
| I3 | action↔execution | Never action before execution; grant not between them |
| I4 | evidence↔grant | Evidence before grant on combined/billing paths |
| I5 | dual FOR UPDATE grant with opposite domain order | Single documented order |

Additional: INCLUDE_IN_REGISTER_VS_CLOSE (Alternative A); CLEANUP_VS_ACTIVE_OPERATION; MARKER_SAVEPOINT_VS_REPEATED_WRITER (DWL addendum).

## Remaining blockers

1. Global order not accepted (`GLOBAL_LOCK_ORDER_ACCEPTED=NO`) — C/G/J docs accepted with **implementation/runtime gates**
2. Cleanup not accepted for activation
3. Runtime proofs for I1–I5 / Alternative A / company-match / PG-R3-01..06 not executed
4. Deadlock retry ≠ deadlock prevention proof
5. `IMPLEMENTATION_AUTHORIZED=NO`
