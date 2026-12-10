# Transaction and replay contract (R3.1)

## Principles

1. **ARGUMENT_IDENTITY_RESIDUAL_ACCEPTED=NO**
2. **CALLER_SETTABLE_GUC_AS_AUTHORITY_ACCEPTED=NO**
3. **SERVICE_LOGIN_ALONE_PROVES_ACTOR_AUTHORITY=NO**
4. Pre-transaction grant check alone is **not** authority
5. **POST_LOCK_AUTHORIZATION_REQUIRED=YES**
6. Lock graph: `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md`
   `GLOBAL_LOCK_ORDER_ACCEPTED=NO`
7. Marker before action lock; bidirectional SAVEPOINT tuple — `DWL_SHARED_GRANT_ADDENDUM_DRAFT.md`
8. Billing include-in-register follows **Alternative A** unified order (G-SDA-LOW-003): natural key → unique-wait → register FOR UPDATE → company + lifecycle → item locks → execution segment → grant → mutation
9. Whole-txn deadlock retry `SQLSTATE 40P01` where specified — **not** deadlock-prevention proof
10. Race-free check-to-effect **not claimed** without runtime evidence

## Expiry and time source (C-SDA-MED-004)

| Field | Design |
| --- | --- |
| EXPIRY_COMPARISON_TIME_SOURCE | **`clock_timestamp()`** (or equivalent wall-clock advancing during waits) — **not** `transaction_timestamp()` alone |
| Why not `transaction_timestamp()` alone | Fixed at `BEGIN`; misses grant expiry during lock wait |
| `statement_timestamp()` | Advances per statement but weaker than clock for long waits inside one statement; prefer `clock_timestamp()` for expiry/revocation recheck |
| EXPIRY_CHECK_POSITION | After last required domain lock **and** after grant row lock (if taken), immediately before consume/effect |
| REVOCATION_CHECK_POSITION | Same as expiry — re-read `revoked_at` at that point |
| GRANT_LOCK_MODE | `FOR UPDATE` when consuming; share/snapshot only when policy is non-consuming read |
| AUTHORIZATION_LINEARIZATION_POINT | Successful post-lock grant validation + consume decision inside the writer/billing entrypoint (point at which authorization is accepted for this attempt) |
| PROTECTED_EFFECT_LINEARIZATION_POINT | Successful `INSERT`/`mutation` of the protected effect in the **same** transaction after authorization linearization |
| Window between auth check and effect | Minimized by same entrypoint / no user SQL between; **not claimed race-free** without runtime proof |
| Decision vs visibility | Authorization/effect linearization ≠ visibility to other sessions; visibility is **COMMIT** |
| UNKNOWN_COMMIT_BEHAVIOR | Client uses service idempotency; must not mint broader grant; no duplicate financial/decision effect |

### Future runtime tests (PROPOSED_NOT_RUN)

- Grant expires during domain lock wait
- Grant expires during grant lock wait
- Concurrent grant revocation
- Concurrent evidence revocation
- Long-running transaction
- Deadlock retry after grant expiry

**Race absence not asserted** without those proofs.

## Lifecycle (logical)

```
Issue grant
  → BEGIN
  → Marker INSERT (DWL writer; before action lock) [shipment path]
  → Domain locks:
       Billing include/known-register: Alternative A / known-register order
       (register natural-key resolve/lock/unique-wait BEFORE execution)
       Shipment: execution→revision→action
  → Post-lock fresh domain read (+ Billing company-match when register locked)
  → Grant lock (if consume) + fresh grant read using clock_timestamp()
       immediately before consume (after final required domain + grant locks)
  → Consume + idempotency + protected effect (atomic tuple)
  → COMMIT | ROLLBACK
```

Any remaining SQL between final authorization validation and protected effect must be identified at implementation; window is minimized but **not** claimed race-free without proof.

## Atomic effects (bidirectional)

See DWL addendum. Spend ↔ decision ↔ marker ↔ command record must not leave one-sided residues after SAVEPOINT/nested rollback.

## Four independent idempotency mechanisms (preserved)

1. Billing settlement
2. Shipment execution command
3. Document grant spend
4. Future scoped grant consumption

## Document external effects (preserved)

SQL rollback ≠ object-storage rollback; separate recovery required.

## Connection pool reuse

No ambient tenant/actor/grant across checkouts.
