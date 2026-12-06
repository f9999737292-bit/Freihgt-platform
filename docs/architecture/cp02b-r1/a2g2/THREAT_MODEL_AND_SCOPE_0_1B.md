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

- READ COMMITTED plus a decision INSERT that does not lock `transport.transport_execution_actions` can still change the latest decision after the recheck statement. MED-002 is designed, and it is not fully closed until that writer lock is proved.
- The shared `freight` login can bypass grants until the billing pool no longer uses an owner or superuser session.
- `SECURITY BARRIER` is not tenant isolation.
- Evidence pins are immutable, but document status, intent status, revision, and owner are not.
- A newer document version does not revoke the pinned file under the `000108` rule.
- `documents.owner_company_id` equal to the execution carrier is not a current rule.
- `LoadShipmentContext` and `GetShipmentStatus` cannot load a shipment whose tenant differs from the actor. Cross-tenant carrier authority is specified and is not reachable through those queries.
- Repository methods skip Recheck when the context is unbound. 0.1B must fail closed on the five methods when the flag is on.
- PR #429 can change document mutation behavior before 0.1B. PR #430 does not change this schema. Neither is merged here.
- Tests A2G2-001..030 are specified and not run.

`FULL_TRANSACTIONAL_AUTHORITY_READY=NO`.

## Open decisions for the Controller

1. Migration number, after other agents.
2. Whether the decision writer must lock the action before a new `decision_version`.
3. Whether a newer `document_versions.version_number` must deny a still-pinned file.
4. Whether document `owner_company_id` must equal the execution carrier, beyond equality with evidence `owner_company_id`.
5. The billing login split away from `freight`.
6. Any `EXECUTE` on `transport.pod_completed_delivery_evidence_exists` for billing. This design says no.

## 0.1B implementation scope, not started

Allowed only after J reviews this discovery and the Controller assigns the migration number and the open decisions:

- The migration in `MIGRATION_PROPOSAL.md`.
- A billing authority that uses `QuerierFrom` and the definer.
- `pod_bind.go` passes the querier and discards the pre-transaction covered bit.
- Proof and protected acceptance are derived inside the five transactions.
- Document status allowlist replaces `terminalDocument`'s default.
- The five repository methods fail closed when the flag is on and no recheck is bound.
- PostgreSQL tests A2G2-001..030.
- Flag remains default false. No staging, production, payment, pricing, or VAT change.

Not in 0.1B: shipment-service edits, document-service edits, gateway edits, grants to `shipment_runtime`, runtime activation, merge of this discovery by itself.
