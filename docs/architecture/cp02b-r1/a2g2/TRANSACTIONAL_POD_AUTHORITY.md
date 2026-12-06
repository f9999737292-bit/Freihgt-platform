# Transactional POD authority

## What production does today

`services/billing-register-service/internal/podguard/gate.go` defines `Subject`, `ShipmentView`, `ActionView`, `EvidenceView`, `Authority.Load`, `Admit`, `Evaluate`, `Querier`, and `QuerierFrom`.

`ProductionGate(false)` returns a disabled gate. `ProductionGate(true)` calls `NewGate(UnavailableAuthority{})`. `UnavailableAuthority.Load` returns `ErrUnavailable` and reads no table.

`services/billing-register-service/internal/service/pod_bind.go` `bindPodWrite` stores a recheck closure only when the gate is enabled. That closure calls `gate.Admit` again and discards the `Querier` argument. `Recheck` puts a non-nil querier on the context, and the repository passes the open `pgx.Tx`, but no authority calls `QuerierFrom`. Holding `pgx.Tx` does not prove the evidence rows are still current.

`pool.Begin` in `withAuditTx` and `withRegisterAuditTx` sets no isolation level. PostgreSQL's default for that begin is READ COMMITTED: each statement takes a new snapshot. A statement that does not read the evidence row will not notice a commit that happened after the previous statement.

## Source inventory

Client `pod_required` is not an input. `Evaluate` reads only `ShipmentView`. Actor-supplied tenant ids are not copied onto shipment, operating, or document pins. `Subject.BillingActorTenant` is compared with a server-owned tenant, and a mismatch is `POD_BILLING_TENANT_UNAUTHORIZED`.

| Fact | Owner | Table and columns | Tenant and company | Transactional availability | Privilege today | Trust boundary |
| --- | --- | --- | --- | --- | --- | --- |
| Shipment owner | shipment-service | `transport.shipments`: `id`, `tenant_id`, `status`, `carrier_company_id`, `shipper_company_id`, `deleted_at`, `version` (`000003`) | `tenant_id` is the shipment tenant. `carrier_company_id` is nullable. `shipper_company_id` is not the settlement buyer | Billing reads it on the pool, before the write transaction, with `tenant_id = actor tenant` | No `billing_runtime` role exists. `000103` says login `freight` remains the shared login | This predicate cannot see a shipment whose tenant differs from the billing tenant |
| Operating execution | shipment-service | `transport.transport_executions`: `id`, `operating_tenant_id`, `carrier_company_id`, `current_revision_id` (`000088`) | Operating tenant and carrier company live on this row | Not read by billing. Shipment locks it `FOR UPDATE` before `000108` | `shipment_runtime` can update executions (`000103` / `000105`). No RLS | `xmax = pg_current_xact_id_if_assigned()` is a same-transaction lock assertion, not a tenant authorization |
| Active shipment slot | shipment-service | `transport.transport_execution_active_shipments`: `shipment_tenant_id`, `shipment_id`, `execution_id` | Shipment tenant may differ from `operating_tenant_id` | Used by shipment's financial guard, not by billing | shipment_runtime | Unbound means no slot and no participant |
| Cargo participant | shipment-service | `transport.transport_execution_participants`: `execution_id`, `shipment_id`, `shipment_tenant_id`, `cargo_id`, `shipment_version`, `cargo_version` | Same split | Same | Same | Historical participants are not unique; the active slot is |
| Active revision | shipment-service | `transport.transport_execution_revisions`: `id`, `execution_id`, `operating_tenant_id`, `status` in `ACTIVE` or `SUPERSEDED`. One active row per execution | Operating tenant | Shipment re-reads after the execution lock | Same | `current_revision_id` can move |
| Delivery action | shipment-service | `transport.transport_execution_actions`: `id`, `execution_stop_id`, `shipment_id`, `shipment_tenant_id`, `cargo_id`, `action_type` in `PICKUP` or `DELIVERY`, `status` in `PENDING`, `COMPLETED`, `FAILED`, `CANCELLED` | Shipment tenant on the action | Same | Same | Action status is not completed evidence |
| Revision membership | shipment-service | `transport.transport_execution_revision_actions`: `revision_id`, `action_id`, `membership` in `INTRODUCED`, `INHERITED_COMPLETED`, `INHERITED_IN_SERVICE`, `SUPERSEDED` | Via the revision | Same | Same | `SUPERSEDED` is not applicable |
| Stop | shipment-service | `transport.transport_execution_stops`: `id`, `execution_id`, `operating_tenant_id` | Operating tenant | Same | Same | Stop id is a pin, not a tenant |
| Latest requirement | shipment-service | `transport.transport_execution_pod_requirement_decisions` (`000098`). Latest is `decision_version` for `(operating_tenant_id, execution_action_id)`. Columns used: `decision_state`, `pod_required`, `required_document_type`, `execution_revision_id`, `execution_stop_id`, `shipment_id`, `cargo_id`. There is no `shipment_tenant_id` column | Operating tenant. KNOWN and `pod_required=true` requires `required_document_type` exactly `POD`. KNOWN and false requires that type NULL. UNKNOWN requires both NULL | Append-only. A newer version is an INSERT | `shipment_runtime` has SELECT (`000105`) | A missing row is not `pod_required=false` |
| Evidence pins | document-service | `documents.pod_delivery_action_evidence` (`000099`). Pins include both tenants, execution, action, stop, shipment, cargo, `owner_company_id`, `document_id`, `document_version_id`, `document_file_id`, `upload_intent_id` | CHECK forces `document_tenant_id = operating_tenant_id`. Shipment tenant is a separate column | BEFORE UPDATE always raises `POD_ACTION_EVIDENCE_IMMUTABLE`. The row is not revised in place | `shipment_runtime` has no SELECT. `000108` is SECURITY DEFINER and is granted only to `shipment_runtime` | Immutable pins do not freeze the document or the intent |
| Completed intent | document-service | `documents.pod_delivery_action_upload_intent.status` in `pending`, `uploaded`, `completed` | Same tenant CHECK | Pin columns are immutable. Status is not in that trigger | Same definer path | Only `completed` counts. `uploaded` does not |
| POD document | document-service | `documents.documents` (`000005`): `tenant_id`, `document_type`, `document_status`, `owner_company_id`, `related_entity_type`, `related_entity_id`, `deleted_at`, `version` | Document tenant must equal evidence document tenant | Status and `deleted_at` are mutable | `shipment_runtime` has SELECT on this table from `000105`. That grant is not a billing grant | `version` is the document row version, not `document_versions.version_number` |
| Bound version and file | document-service | `documents.document_versions` (`id`, `document_id`, `version_number`) and `documents.document_files` (`id`, `document_id`, `document_version_id`) | Through the document | A new version is a new row. Evidence keeps its original ids | Read inside `000108` only | `000108` checks pin equality. It does not require `max(version_number)` |
| Buyer company | billing, from commercial rows | `transport.transport_order_rate_snapshots.buyer_company_id` when `pricing_model_version = SNAPSHOT_V1`, else `rfx.rfx_award_transport_orders.buyer_company_id` | Both queries in `LoadShipmentContext` also filter `tenant_id` to the actor tenant | Pool read before the settlement transaction | Shared login | Not a client field |
| Legacy POD boolean | billing | `documents.documents` exists for tenant, `related_entity_type = SHIPMENT`, type `POD`, `deleted_at IS NULL` | Actor tenant | Pool read. No status predicate | Shared login | Used only when protected evidence was not accepted |
| Register membership | billing | `billing.billing_registers`, `billing.billing_register_items.shipment_id` | `billing.billing_registers.tenant_id` | Locked inside the billing transaction on the guarded paths | Billing already writes these tables | This lock does not lock documents or executions |

`000108` joins the locked execution to the active revision, a non-superseded DELIVERY action, evidence, a completed intent with the same pins, a POD document that is not deleted and whose status is not `CANCELLED`, `ARCHIVED`, or `REJECTED`, the pinned version, and the pinned file. It does not read `owner_company_id`. It does not compare a billing actor. Billing must not `EXECUTE` this function and must not `SET ROLE shipment_runtime`.

## Buyer contract

The server row is authoritative.

- Shipment tenant is `transport.shipments.tenant_id` found through `transport.transport_execution_active_shipments` or the participant key, not through the actor tenant.
- Buyer company is the snapshot or award `buyer_company_id` on that shipment's transport order, re-read on the open billing transaction.
- Admit a buyer only when `Subject.ActorKind` is `BUYER`, `Subject.ActorCompanyID` equals that buyer company, and `Subject.BillingActorTenant` equals the shipment tenant.
- Any other combination, a null company, or a missing commercial row is deny. The client does not supply the pin that is trusted.

## Carrier contract

- Operating tenant and carrier company come from `transport.transport_executions`.
- Admit a carrier only when `Subject.ActorKind` is `CARRIER`, `Subject.ActorCompanyID` equals `carrier_company_id`, and `Subject.BillingActorTenant` equals `operating_tenant_id`.
- The shipment tenant may differ. The protected function loads the shipment by id and resolves the execution from `transport.transport_execution_active_shipments` or the participant key using that server tenant. It admits the carrier only when the actor tenant is `operating_tenant_id` and the actor company is `carrier_company_id`. Today's `LoadShipmentContext` and `GetShipmentStatus` filter `tenant_id` to the actor and are not called on this path. Unknown and unauthorized shipments return the same `POD_AUTHORITY_DENIED`. The function does not return the foreign shipment row.

## Cross-tenant contract

Document tenant equals operating tenant, which is already a CHECK on the evidence and intent tables. Evidence `shipment_tenant_id` must equal the action and the shipment row. It is not rewritten to the billing tenant. A billing tenant that is neither the shipment tenant of a buyer nor the operating tenant of the carrier is denied. A document whose `tenant_id` differs from the evidence operating tenant is denied.

Company equality is actor-to-buyer or actor-to-execution-carrier, plus `documents.documents.owner_company_id = documents.pod_delivery_action_evidence.owner_company_id`. Decision 003 does not require that owner to equal the carrier. `author_driver_id`, `author_company_id`, and `shipper_company_id` are not financial relationships. A scenario that needs them is unsupported.

## Pins that must match

For every applicable DELIVERY action on the current ACTIVE revision, membership not `SUPERSEDED`: execution id, action id, stop id, shipment id, shipment tenant, cargo id, operating tenant, document tenant. The latest decision row supplies `decision_state`, `pod_required`, `required_document_type`, and `execution_revision_id`. A missing decision, `UNKNOWN`, a null `pod_required`, an inactive revision, or an empty action list on an execution-bound shipment is deny. A shipment with neither an active slot nor a participant stays on the legacy documentary check and does not set protected acceptance.

## Document type, version, and intent

Mandatory `KNOWN` requires `required_document_type` exactly `POD` and `documents.documents.document_type` exactly `POD`. Empty type is deny. Any other type from `chk_document_type` is deny. The type list in `000005` is `ETRN`, `EPD`, `WAYBILL`, `POD`, `DISCREPANCY_ACT`, `CLAIM`, `INVOICE`, `VAT_INVOICE`, `ACT`, `UPD`, `ECMR`. No new type is added.

The completed intent status must be exactly `completed`. `pending` and `uploaded` are deny.

The evidence's `document_version_id` and `document_file_id` must belong to that document, matching `000108`. Decision 003 freezes that pin. A later `document_versions` row does not revoke it. Explicit revocation is a denied document status, a non-null `deleted_at`, an intent that is not `completed`, a revision that is not `ACTIVE`, membership `SUPERSEDED`, or a newer decision read after the action lock. The pinned row remains the audit record when current eligibility is false.

## Document status allowlist

`chk_document_status` in `000005` allows only:

`DRAFT`, `READY_FOR_SIGNING`, `SIGNING_IN_PROGRESS`, `SIGNED`, `SENT_TO_OPERATOR`, `ACCEPTED`, `REJECTED`, `ARCHIVED`, `CANCELLED`.

`000108` rejects `CANCELLED`, `ARCHIVED`, and `REJECTED`, and also requires `deleted_at IS NULL`. The billing allowlist for a protected POD is therefore exactly:

`DRAFT`, `READY_FOR_SIGNING`, `SIGNING_IN_PROGRESS`, `SIGNED`, `SENT_TO_OPERATOR`, `ACCEPTED`.

Empty, unknown, and any other string are deny. `terminalDocument` in `gate.go` does the opposite: its default branch accepts every string that is not one of the three terminals, including an empty status. That is the LOW-001 defect. 0.1B replaces that default with the allowlist above. It does not add statuses.

## Initial Admit and transactional Recheck

Initial Admit runs before `pool.Begin`. It may reject a request without opening a transaction. It must not be the value that is trusted at commit.

Transactional Recheck runs on the open `pgx.Tx` after the billing row locks for that path and before the financial insert or status update. `Authority.Load` must call `QuerierFrom`. If no querier is present, the protected load fails closed. The load must not call `pool.Query`, `pool.Acquire`, or HTTP.

The closure in `pod_bind.go` must stop discarding the querier. `Admission.Covers` from the first Admit must not be stored and reused. The covered bit is derived again from the in-transaction evaluation and is the only bit passed to `SettlementDocumentaryProof`.

`ProtectedEvidenceAccepted` is currently set in `FreightSettlementService.Create` before `CreateSettlement`. `CreateSettlement` evaluates `SettlementDocumentaryProof` before `withAuditTx`. A later Recheck cannot clear a stale true. 0.1B moves that proof decision to after the in-transaction evaluation. Mandatory changed to optional clears the protected bit and leaves the legacy `HasPOD` check, which is also re-read in the same transaction. Optional changed to mandatory denies when evidence is missing, even if the first Admit was optional.

## Failure

Unknown, incomplete, mismatched, or unreadable authority is deny. The billing transaction rolls back. No settlement, item, inclusion, or close status is committed. Production without the future reader remains `UnavailableAuthority`.
