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

- An unlocked decision INSERT can still land. The protocol and the future trigger are specified. They are not installed. That is J-A2G2-MED-001. Design status is DESIGN_REMEDIATED. Runtime status is RUNTIME_OPEN.
- The shared `freight` login can still bypass grants. That is J-A2G2-HIGH-001. The dedicated login is specified and not created.
- `FOR KEY SHARE` was the wrong reader lock. The matrix corrects it as `ARCH_CORRECTION=KEY_SHARE_NON_KEY_UPDATE_CONFLICT`. It is not J-A2G2-HIGH-001.
- The protected path is specified to avoid `LoadShipmentContext`. The code still uses it. That is J-A2G2-MED-002. Runtime status is RUNTIME_OPEN.
- The definer contract is written and not created. That is J-A2G2-MED-003. Runtime status is RUNTIME_OPEN.
- An unbound repository context still skips Recheck. That is J-A2G2-LOW-001. Runtime status is RUNTIME_OPEN.
- The legacy HasPOD query still ignores document status. That is J-A2G2-LOW-002. Runtime status is RUNTIME_OPEN.
- Empty and unknown document statuses are still accepted by `terminalDocument`. That is J-A2G2-LOW-003. Runtime status is RUNTIME_OPEN.
- J-A2G-MED-002, J-A2G-R1-LOW-001, and J-A2G-R1-LOW-002 stay open at runtime. The covered bit, the status allowlist, and the in-transaction read are specified here and are not in the binary.
- Table `SELECT` for legacy billing SQL is not row isolation.
- Tests A2G2-001..045 are specified and not run.

`FULL_TRANSACTIONAL_AUTHORITY_READY=NO`. `RUNTIME_FINDINGS_CLOSED=NO`.

## Decisions already taken

Recorded in `CONTROLLER_DECISIONS_0_1A_R2.md`. Migration number remains unassigned. The decision writer must lock the action. A newer document version does not revoke a pin. Document owner must equal evidence owner and need not equal the carrier. Billing uses its own login. Billing does not execute `000108`.

## Finding verdicts

The canonical text, evidence, stage, and tests for J-A2G2-HIGH-001, MED-001, MED-002, MED-003, LOW-001, LOW-002, LOW-003, and LOW-R2-001 are in `CANONICAL_FINDINGS_REGISTER_R3.md`. Design status for those rows is DESIGN_REMEDIATED. Runtime status is RUNTIME_OPEN, except LOW-R2-001, which is documentation. The R1 review body was not available here. The identifier source is the Controller register, not a retrieved review comment.

J-A2G-MED-002, J-A2G-R1-LOW-001, and J-A2G-R1-LOW-002 remain DESIGN_REMEDIATED and RUNTIME_OPEN. They are earlier billing-guard findings, not the A2G2 identifiers above.

## Stages, not started

Names are fixed. There is no B4.

- A2G2-0.1B1 Dedicated Billing Login and Legacy Privileges. Contract: `A2G2_0_1B1_IMPLEMENTATION_CONTRACT.md`.
- A2G2-0.1B2 Shared Writer Lock Contract and SQL Authority.
- A2G2-0.1B3 Five-Path Transactional Billing Integration.
- A2G2-0.1C Full PostgreSQL Security and Concurrency Acceptance.

None is started.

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
