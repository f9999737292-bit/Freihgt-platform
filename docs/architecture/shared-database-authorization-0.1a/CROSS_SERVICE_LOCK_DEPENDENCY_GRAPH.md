# Cross-service lock dependency graph (design)

`GLOBAL_LOCK_ORDER_ACCEPTED=NO_PENDING_REVIEWS`  
Addresses **C-SDA-MED-001** and **G-SDA-MED-004**. Not runtime-proven.

## Distinctions

| Concept | Meaning |
| --- | --- |
| Lock acquisition | Takes a row lock (FOR UPDATE / FOR SHARE / FOR NO KEY UPDATE) |
| Fresh read | Re-reads server-owned row after locks; not itself a lock |
| Grant validation | Compares grant columns to locked/fresh domain rows |
| Grant consumption | Spend / mark consumed under policy |
| Post-lock authorization | Mandatory after the **last required domain lock** for that operation |

A grant check before BEGIN or before the last domain lock is **not** authority.

## Proposed Shipment Decision Writer order

```
Execution FOR UPDATE/SHARE (as DWL requires)
  → Revision FOR SHARE / required mode
  → Action FOR NO KEY UPDATE
  → proposed Grant row lock (strongest mode used in this txn)
  → fresh grant read (expires_at, revoked_at, bindings)
  → grant consumption (same txn as decision)
  → Decision INSERT
```

**Status:** PROPOSED for Agent C confirmation. Not finally approved.

## Proposed Billing protected path order

From PR435 `TRANSACTION_LOCK_ORDER.md` at `229e75e8`, plus grant slot:

```
(1) Register FOR UPDATE          — when register object exists
(2) Register items FOR UPDATE    — when close/items path requires
(3) Execution FOR SHARE
(4) Revision FOR SHARE
(5) Action (DELIVERY) FOR SHARE
(6) Decision fresh read          — no lock on old decision row
(7) Documents FOR SHARE
(8) Intents FOR SHARE
(9) Evidence FOR SHARE
(10) proposed Grant validation / fresh grant read (+ lock if consuming)
(11) Financial effect
```

| Path | Notes |
| --- | --- |
| create-settlement | No register; starts at execution (3) |
| include-in-register | Still rechecks (3)–(9) before inserting a new register |

**Safe billing grant slot (if later accepted):** after (9), before financial mutation.

## Lock purposes

| Concern | Lock / rule |
| --- | --- |
| Grant validation | Prefer share/snapshot after domain locks; FOR UPDATE when consuming |
| Grant revocation | Lock grant row; must not take execution before grant when only revoking |
| Grant consumption | Same txn as protected effect; unique spend |
| Marker creation | Same txn as spend+effect; marker ≠ actor authority |
| Decision insertion | After action lock + grant validation |
| Evidence revocation | Evidence/document/intent locks before grant validation on billing path |
| Settlement mutation | After billing domain chain + grant validation |
| Replay | Idempotency store separate; re-run full lock order on retry |
| Cleanup | Must not invert live writer/reader orders |

## Inversion scenarios (Agent G I1–I5)

| ID | Scenario | Design response |
| --- | --- | --- |
| I1 | Writer holds execution, waits grant; billing holds grant, waits execution | Billing must not lock grant before execution (3) |
| I2 | Billing holds grant, waits register; other txn holds register, waits grant | Billing must not lock grant before register (1) when register present |
| I3 | Action locked before execution | Forbidden; grant between those locks does not fix deadlock |
| I4 | Billing validates grant after action but before evidence | Evidence revocation missed → grant after (9) |
| I5 | Two FOR UPDATE on grant with opposite execution/register order | Single documented order; unique spend does not remove deadlock |

## DESIGN_BLOCKER

Until Agents C and G accept one non-inverting combined graph:

- `GLOBAL_LOCK_ORDER_ACCEPTED=NO_PENDING_REVIEWS`
- B2/B3 / AUTH-0.3B writer EXECUTE remain blocked by architecture acceptance
- B1B-1 remains independent (`AUTH-C010`)
