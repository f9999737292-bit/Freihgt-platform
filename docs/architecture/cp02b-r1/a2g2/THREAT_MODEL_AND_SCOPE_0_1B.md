# Threat model, residual risk, and 0.1B scope

## Threats addressed by the design

| Threat | Control |
| --- | --- |
| Client `pod_required` or a client tenant pin | `Evaluate` ignores client policy. Tenants come from server rows |
| Buyer using a carrier tenant, or the reverse | Separate comparisons. No collapse into one billing tenant |
| Foreign tenant or wrong company | Deny, no insert |
| Empty or non-POD required type | Deny from the decision row |
| Empty or unknown document status | Explicit allowlist. Default accept is removed |
| Stale first Admit, including `Admission.Covers` | Covered bit recomputed after locks, before proof and before insert |
| Register membership swap | Existing register and item locks, then set compare |
| Broad SELECT or `shipment_runtime` | Execute-only definer. No execute of `000108` for billing |
| `xmax` used as billing tenant authority | Not used. It remains a shipment lock assertion only |
| HTTP or a second pool connection under locks | `QuerierFrom` only |
| PUBLIC execute | `REVOKE ALL FROM PUBLIC` |

## Residual risks

- An unlocked decision INSERT can still land. The protocol and the future trigger are specified. They are not installed. This is design remediation of J-A2G2-MED-001, not a runtime close.
- `FOR KEY SHARE` was the wrong reader lock. The matrix corrects it. That is design remediation of J-A2G2-HIGH-001, not a runtime close.
- The dedicated login is specified. The pool still uses the shared login. J-A2G2-MED-003 is not runtime closed.
- The protected path no longer uses `LoadShipmentContext`. The code still does. J-A2G2-MED-002 is not runtime closed.
- Explicit revocation, owner equality with the evidence row, and the refusal to require owner equals carrier are frozen. J-A2G2-LOW-001 is not runtime closed.
- The definer contract is written and not created. J-A2G2-LOW-002 is not runtime closed.
- The five paths fail closed in the design when context is unbound. The repository still skips an unbound recheck. J-A2G2-LOW-003 is not runtime closed.
- J-A2G-MED-002, J-A2G-R1-LOW-001, and J-A2G-R1-LOW-002 stay open at runtime. The covered bit, the status allowlist, and the in-transaction read are specified here and are not in the binary.
- Table `SELECT` for legacy billing SQL is not row isolation.
- Tests A2G2-001..045 are specified and not run.

`FULL_TRANSACTIONAL_AUTHORITY_READY=NO`. `RUNTIME_FINDINGS_CLOSED=NO`.

## Decisions already taken

Recorded in `CONTROLLER_DECISIONS_0_1A_R2.md`. Migration number remains unassigned. The decision writer must lock the action. A newer document version does not revoke a pin. Document owner must equal evidence owner and need not equal the carrier. Billing uses its own login. Billing does not execute `000108`.

## Finding verdicts

| Finding | Verdict |
| --- | --- |
| J-A2G2-HIGH-001 | DESIGN_REMEDIATED |
| J-A2G2-MED-001 | DESIGN_REMEDIATED |
| J-A2G2-MED-002 | DESIGN_REMEDIATED |
| J-A2G2-MED-003 | DESIGN_REMEDIATED |
| J-A2G2-LOW-001 | DESIGN_REMEDIATED |
| J-A2G2-LOW-002 | DESIGN_REMEDIATED |
| J-A2G2-LOW-003 | DESIGN_REMEDIATED |
| J-A2G-MED-002 | DESIGN_REMEDIATED |
| J-A2G-R1-LOW-001 | DESIGN_REMEDIATED |
| J-A2G-R1-LOW-002 | DESIGN_REMEDIATED |

The J review body was not present on PR #431 when this freeze was written. The mapping follows the Controller task: HIGH-001 is the `FOR KEY SHARE` error, MED-001 is the writer and snapshot protocol, MED-002 is the cross-tenant carrier path, MED-003 is the dedicated login, and the lows are revocation and owner, the definer contract, and the five-path fail-closed tests. None of these are `RUNTIME_CLOSED`.

## Stages, not started

A2G2-0.1B1, A2G2-0.1B2, A2G2-0.1B3, and A2G2-0.1C are defined in the decision record. None is started.

## 0.1B implementation scope, not started

Allowed only after a later Controller GO that assigns migration numbers:

- The migration in `MIGRATION_PROPOSAL.md`.
- A billing authority that uses `QuerierFrom` and the definer.
- `pod_bind.go` passes the querier and discards the pre-transaction covered bit.
- Proof and protected acceptance are derived inside the five transactions.
- Document status allowlist replaces `terminalDocument`'s default.
- The five repository methods fail closed when the flag is on and no recheck is bound.
- PostgreSQL tests A2G2-001..045. They are not run in this freeze.
- Flag remains default false. No staging, production, payment, pricing, or VAT change.

Not in 0.1B: shipment-service edits, document-service edits, gateway edits, grants to `shipment_runtime`, runtime activation, merge of this discovery by itself.
