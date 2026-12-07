# Agent B / C / G dependency review

## Agent B — Document Write Grant compatibility

**Scope for Agent B dependency review (not implementation):**

| Topic | Status / ask |
| --- | --- |
| Reusable grant semantics | JWT + spend/idempotency is reusable as **Document profile transport**; DB-owned grant is the shared model |
| Reusable issuer contract | WriteAuthority issuer remains Document trusted issuer; do not silently become universal issuer |
| Reusable ownership checks | PR429 ownership authority stays Document-specific |
| Reusable replay protection | `write_grant_spent` / idempotency patterns inform shared spend design |
| Existing txn boundaries | Preserve Document txn + spend atomicity |
| GRANT-018 | OPEN — Agent B to confirm residual vs shared model |
| GRANT-019 | PARTIAL — Agent B to confirm |
| GRANT-020 | OPEN — Agent B to confirm |
| Incompatible assumptions | Document GUC/`SET LOCAL ROLE` must **not** be generalized as shared authority |
| Auto-expand Document grant | **FORBIDDEN** |
| Write authority runtime activation | **FORBIDDEN** in this stage |

## Agent C — Decision Writer (PR432)

| Item | Handling |
| --- | --- |
| PR432 head | Reference `27f6c12c…`; Agent C may resync separately — **do not touch C worktree** |
| C-001..007 | Grant must bind exact Decision Writer operation; locked rows ≠ actor authority |
| C-008..011 | **Not found** on referenced PR432 head materials in Agent A pass — **Controller decision required** to confirm numbering / existence |
| J-DWL-R2-MED-001..003 | Same: verify against Controller / J materials; treat confused-deputy residual as **not accepted** |
| J-DWL-MED-001/002 | Known on DWL track — grant + restricted writer address residual |
| How shared grant proves DW op | `operation` + `object_scope` + `actor` + post-lock validation inside writer txn |
| Implement writer function | **NO** in this stage |

## Agent G — Billing B1A (PR435)

| Item | Handling |
| --- | --- |
| PR435 head | Reference `f3caccb0…` |
| Q-XS-01..11 | Each family → PROFILE_BILLING_CROSS_SCHEMA_READ with **family-scoped** operation/object — no broad SELECT |
| Dedicated Billing Authority Owner | Identity matrix |
| Separate Outbox Worker Login | PROFILE_OUTBOX_SYSTEM_WORKER |
| Outbox process isolation | Required |
| J-B1A-MED-001 / 002 | Shared grant closes identity residual for protected paths; does not replace predicate remediation |
| B1B-3 dependency | Tracked; **do not block** independent B1B-1 predicate work without concrete dependency |
| EXECUTE grants | Not issued in discovery; future EXECUTE only after residual close + profile binding |

## Cross-cutting Controller decisions needed

1. Confirm C-008..011 / J-DWL-R2-MED-* inventory vs C-001..007 / J-DWL-MED-*.
2. Affirm OPTION_B as shared model (Agent G recommendation accepted as design direction, not implementation).
3. Affirm Document grant non-expansion.
4. Affirm ARGUMENT_IDENTITY / GUC / login-alone rejections remain.
5. Sequencing: issuer foundation before service integrations.
