# Integration test matrix

None of these tests are implemented or executed in 0.1A. They are PostgreSQL tests against a billing transaction and the future definer. Fixture tests of `Evaluate` do not satisfy them. Live inter-service HTTP is not part of this matrix.

| ID | Assertion |
| --- | --- |
| A2G2-001 | Buyer, shipment tenant, and snapshot or award buyer company admit one settlement |
| A2G2-002 | Carrier, operating tenant, and `transport.transport_executions.carrier_company_id` admit when the shipment tenant differs |
| A2G2-003 | A billing tenant that is neither of those tenants writes nothing |
| A2G2-004 | A company that is not the server buyer or execution carrier writes nothing |
| A2G2-005 | Mandatory action with no evidence row writes nothing |
| A2G2-006 | `CANCELLED`, `ARCHIVED`, and `REJECTED` write nothing |
| A2G2-007 | Empty and any status outside `chk_document_status` write nothing |
| A2G2-008 | `required_document_type` other than `POD`, including empty, writes nothing |
| A2G2-009 | Evidence version or file that does not belong to the document writes nothing |
| A2G2-010 | Revision not `ACTIVE`, or action `SUPERSEDED`, writes nothing |
| A2G2-011 | Latest decision `UNKNOWN`, missing, or a different revision writes nothing |
| A2G2-012 | Document or intent revoked after the first Admit and before Recheck writes nothing |
| A2G2-013 | A concurrent document or intent change after the recheck statement cannot commit before the billing transaction releases its locks. A decision insert that does not lock the action is recorded as a known residual, not as a pass |
| A2G2-014 | Mandatory to optional inside the transaction clears `ProtectedEvidenceAccepted` and uses a fresh legacy POD read |
| A2G2-015 | Optional to mandatory inside the transaction denies when evidence is absent |
| A2G2-016 | Two creates for one shipment produce one settlement |
| A2G2-017 | Two inclusions produce one register item |
| A2G2-018 | Two closes produce one `CLOSED` transition |
| A2G2-019 | An item inserted under the register lock fails the close whose admitted set lacks that shipment, and the status stays `PAID` |
| A2G2-020 | A denied recheck leaves no settlement, item, link, close, or audit row |
| A2G2-021 | The billing role can execute the definer and complete one admitted write |
| A2G2-022 | The billing role cannot select evidence or transport tables and cannot execute `transport.pod_completed_delivery_evidence_exists` |
| A2G2-023 | A predicate on the function cannot reveal another tenant's row. No broad view is exposed |
| A2G2-024 | A connection returned to the pool does not keep the billing role or another `SET ROLE` |
| A2G2-025 | Flag off still creates a settlement from the legacy POD boolean and the current status rules |
| A2G2-026 | `pod_required=false` does not set the protected bit and still requires the legacy POD boolean for settlement |
| A2G2-027 | `1234.56` at 20 percent remains `246.91` VAT and `1481.47` gross. Null VAT remains zero. Item base `1.255` remains `1.25` |
| A2G2-028 | The same figures through `CalculateItemAmounts` stay unchanged |
| A2G2-029 | `ProductionGate(false)` does not call the definer |
| A2G2-030 | All five paths run in PostgreSQL with the definer on the open transaction, including deny and rollback |

## GRANT-018, GRANT-019, GRANT-020

From `docs/architecture/cp02b-r1/SECURITY_TEST_MATRIX.md` and `docs/architecture/cp02b-r1/b1/DOCUMENT_WRITE_AUTHORITY.md`:

- GRANT-018 is the authorized POD HTTP intent, content, and complete flow, then financial closeout on `pod_delivery_action_evidence`. A2G2-030 does not perform that HTTP flow and does not mark GRANT-018 passed. Agent A still owns the e2e grant path.
- GRANT-019 is zero document, version, file, attachment, ledger, idempotency, evidence, and object writes on a denied document operation. A2G2-020 covers the billing analogue only: zero settlement, item, link, and close. It does not claim the document-service effects.
- GRANT-020 is an authorization or resource change before the write. A2G2-012 and A2G2-013 are the billing evidence form of that idea. They do not claim GRANT-020 passed.

`services/document-service/internal/http/grant_matrix_test.go` already refuses to mark GRANT-018 or GRANT-020 passed from document-service fixtures.
