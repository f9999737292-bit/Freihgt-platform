# Agent C dependency

Billing does not own shipment status. `services/shipment-service/internal/repository/financial_pod_guard.go` `rejectFinancialStatusWithoutPOD` runs inside `ShipmentRepository.updateStatus` when the shipment protected flag is on. The guarded statuses are `DOCUMENTS_COMPLETED`, `READY_FOR_BILLING`, `INCLUDED_IN_BILLING_REGISTER`, and `FINANCIALLY_CLOSED`. The guard locks executions, re-reads the binding, and calls `transport.pod_completed_delivery_evidence_exists` on that transaction. `DELIVERY_CONFIRMED` does not call it. The shipment flag defaults off.

POD evidence is not `FINANCIALLY_CLOSED`. A completed evidence row must not be used by a future task as the only reason to set that status. The shipment status graph remains the owner. Billing never updates these statuses.

## Boundary

| State | Owner | Prerequisite | Billing effect | Failure and replay |
| --- | --- | --- | --- | --- |
| `DELIVERED` | shipment-service | Operational transition. Not a financial evidence step | Settlement create is allowed by today's eligibility, together with the two later statuses | Shipment rolls back its own transaction. Billing is not in that transaction |
| `DOCUMENTS_COMPLETED` and `READY_FOR_BILLING` | shipment-service | When the shipment flag is on, evidence for every applicable DELIVERY action | Register items require one of these statuses. Billing does not set them | A shipment deny leaves the previous status. Billing's own recheck is separate |
| Settlement row | billing | Actor, eligible status, documentary proof or protected evidence | `billing.freight_settlements` | Idempotency key or existing shipment returns one row |
| Register inclusion | billing | Approved settlement and register item rules | Does not set `INCLUDED_IN_BILLING_REGISTER` | Existing link returns the item |
| `PAID` | billing register status | Existing mark-paid and payment-obligation rules | Not a bank payment | Sync of an already paid or closed register returns it |
| Register `CLOSED` | billing | Register status `PAID` and, when the flag is on, the locked shipment set | Does not set `FINANCIALLY_CLOSED` | Already closed returns the row |
| `FINANCIALLY_CLOSED` | shipment-service | Status graph plus, when its flag is on, the shipment evidence guard | Billing does not write it | Shipment rollback removes the status change |

There is no cycle. Billing does not wait for `FINANCIALLY_CLOSED` before settlement create. Shipment does not read billing registers.

## Decision writer

Agent C owns inserts into `transport.transport_execution_pod_requirement_decisions`. The current insert trigger does not lock the action. The shared protocol requires the execution lock, then the revision lock, then `FOR NO KEY UPDATE` on the action, then the insert, in one transaction. That trigger is a later C change. This document does not implement it and does not reserve its migration number.

## Future C task

If shipment status must be proved inside the billing transaction, C exposes a read of the current `transport.shipments.status` for the server shipment tenant, on the caller's querier, without giving billing `shipment_runtime`. C does not add a billing grant. C does not treat a POD row as financial completion. Replay of a denied shipment transition stays in shipment's transaction. This discovery does not change shipment-service.
