# Transaction and replay contract

## Principles

1. **ARGUMENT_IDENTITY_RESIDUAL_ACCEPTED=NO** — function arguments are not actor authority.
2. **CALLER_SETTABLE_GUC_AS_AUTHORITY_ACCEPTED=NO** — `SET LOCAL` / GUCs are not authority.
3. **SERVICE_LOGIN_ALONE_PROVES_ACTOR_AUTHORITY=NO**.
4. A grant check **before** the transaction alone is **not** sufficient (TOCTOU): validation and consumption must occur **inside** the protected transaction, with **post-lock fresh read** where locks are used.

## Lifecycle

```
Issue (trusted issuer)
  → Attach grant_id to request / worker message
  → BEGIN
  → A2G2 lock order (Execution → Revision → Action) when applicable
  → Register-before-authority requirements when applicable
  → Post-lock fresh read of domain rows
  → Validate grant (tenant/company/actor/op/object/expiry/revocation/audience)
  → Consume per consumption_policy (write: spend unique)
  → Protected operation
  → COMMIT | ROLLBACK
```

## Resolution timing

| Phase | Rule |
| --- | --- |
| Before protected op | Grant may be prefetched for UX; **not** authoritative alone |
| Inside transaction | Mandatory validation |
| Fresh authorization | Re-read grant row under appropriate lock / visibility after domain locks |
| Concurrent consumption | Unique spend constraint; second consumer fails closed |
| Rollback | Spend row rolls back with txn → grant remains usable if policy allows re-attempt |
| Idempotent replay | Separate idempotency key may mark success; spent grant + idempotency cooperate (Document pattern) |
| Expiry while waiting on locks | Re-check `expires_at` after lock acquisition; reject if expired |
| Revocation while pending | Re-check `revoked_at` post-lock; reject |
| Transaction-bound effect | Write authority effect exists only if txn commits |
| Unknown outcome | Client must use idempotency; must not mint a new broader grant to “retry harder” |

## A2G2 alignment (Agent C)

- Preserve **Execution → Revision → Action** lock order.
- Honor register-before-authority requirements.
- Post-lock fresh read of server-owned rows.
- Restricted writer contract: entrypoint validates grant; does not trust caller-supplied identity fields as authority.
- **Do not introduce lock inversions** when adding grant-row locks — take grant locks in a documented order relative to A2G2 (prefer: acquire domain locks first per A2G2, then grant validation with non-inverting lock mode, or document grant as non-blocking snapshot + unique spend).

## Read vs write consumption

- **Writes:** single-use spend inside txn; concurrent safe via unique constraint.
- **Reads:** may use txn-bound multi-statement validity without permanent spend, or short-lived multi-use; still fail closed on expiry/revocation/audience.
- **Workers:** idempotent message processing; system scope does not inherit human grants.

## SAVEPOINT, deadlock, unknown outcome

| Topic | Requirement |
| --- | --- |
| SAVEPOINT rollback | Must not preserve an unauthorized protected effect (AUTH-029); proof required before writer activation |
| Deadlock retry | Retry must re-run full post-lock grant validation — not reuse a stale pre-lock decision |
| Unknown transaction outcome | Client uses idempotency; must not mint a broader grant; no duplicate financial effect (AUTH-035) |
| Action-bound idempotency | Required for Decision Writer path (Controller C-010); exact J-DWL-R2-MED-003 string is `UNVERIFIED_REFERENCE` on PR432 |

**Not claimed:** these transaction semantics are proven by practical tests in this docs stage.

## Connection pool reuse

Ambient session state must not carry prior tenant/actor authority across checkouts. Grant identity is passed **per operation** (grant_id / spend token), not left in session GUCs as authority.
