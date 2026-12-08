# Transaction and replay contract

## Principles

1. **ARGUMENT_IDENTITY_RESIDUAL_ACCEPTED=NO**
2. **CALLER_SETTABLE_GUC_AS_AUTHORITY_ACCEPTED=NO**
3. **SERVICE_LOGIN_ALONE_PROVES_ACTOR_AUTHORITY=NO**
4. Pre-transaction grant check alone is **not** authority (TOCTOU).
5. **POST_LOCK_AUTHORIZATION_REQUIRED=YES** after the last required domain lock.
6. Inter-service lock graph: see `CROSS_SERVICE_LOCK_DEPENDENCY_GRAPH.md`.  
   `GLOBAL_LOCK_ORDER_ACCEPTED=NO_PENDING_REVIEWS`.

## Lifecycle (logical)

```
Issue (trusted issuer)
  → Attach grant_id
  → BEGIN
  → Domain locks per service path (Shipment or Billing graph)
  → Post-lock fresh read of domain rows
  → Fresh grant validation (bindings, expiry, revocation, audience)
  → Consume per policy (writes: unique spend) in SAME txn as protected effect
  → Protected operation (+ marker/idempotency as applicable)
  → COMMIT | ROLLBACK
```

## Atomic effects (C-SDA-MED-003)

Must co-commit or co-rollback when used together:

| Artifact | Rule |
| --- | --- |
| Scoped grant consumption | Same txn as protected result |
| Transaction marker | Same txn; **not** actor authority |
| Protected decision / financial effect | Same txn as spend |
| Idempotency record | Same txn visibility rules as effect |

| Case | Requirement |
| --- | --- |
| SAVEPOINT rollback of protected result | Spend must roll back; no autonomous spent grant |
| Nested subtransactions | Must not commit spend while rolling back effect |
| Concurrent consumption | Unique spend; second fails closed |
| Unknown commit outcome | Use service idempotency store; no broader grant mint |
| Whole transaction retry | Full lock order + fresh grant validation |
| Expiry / revocation during lock wait | Re-check after last domain lock; deny |
| Full txn rollback | Grant correctly released for legitimate retry |

**Not proven** by practical PostgreSQL tests in this stage.

## Four independent idempotency mechanisms

1. Billing settlement idempotency  
2. Shipment execution command idempotency  
3. Document grant spend  
4. Future scoped grant consumption  

Unique key without authorization tuple + request binding is insufficient for all replay scenarios. Stores must not be merged.

## Document external effects

SQL rollback does **not** prove object-storage mutation rollback. Document profile requires separate recovery/idempotency for external effects.

## A2G2 / Billing notes

- Shipment: preserve Execution → Revision → Action before grant/decision (proposed slot in lock graph).
- Billing: register-before-authority when register exists; grant after evidence lock (proposed).
- Do not introduce lock inversions (I1–I5 analyzed in lock graph).
- Deadlock retry repeats full order and fresh grant read.
- Advisory locks and `xact_id` markers are **not** actor authority.

## Connection pool reuse

No ambient tenant/actor/grant authority across checkouts. Pass grant_id per operation.
