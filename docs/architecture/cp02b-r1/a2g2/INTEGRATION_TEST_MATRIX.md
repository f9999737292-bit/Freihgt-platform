# Integration test matrix

None of these tests are implemented or executed. They are design specifications. A row here is not a pass. Fixture tests of `Evaluate` do not satisfy them. Live inter-service HTTP is not part of this matrix.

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
| A2G2-022 | The billing login cannot select evidence, intent, execution, revision, action, or decision tables, and cannot execute `transport.pod_completed_delivery_evidence_exists`. Legacy `SELECT` on `transport.shipments` and `documents.documents` is a separate assertion in A2G2-045 |
| A2G2-023 | A predicate on the function cannot reveal another tenant's row. No broad view is exposed |
| A2G2-024 | A connection returned to the pool does not keep the billing role or another `SET ROLE` |
| A2G2-025 | Flag off still creates a settlement from the legacy POD boolean and the current status rules |
| A2G2-026 | `pod_required=false` does not set the protected bit and still requires the legacy POD boolean for settlement |
| A2G2-027 | `1234.56` at 20 percent remains `246.91` VAT and `1481.47` gross. Null VAT remains zero. Item base `1.255` remains `1.25` |
| A2G2-028 | The same figures through `CalculateItemAmounts` stay unchanged |
| A2G2-029 | `ProductionGate(false)` does not call the definer |
| A2G2-030 | All five paths run in PostgreSQL with the definer on the open transaction, including deny and rollback |
| A2G2-031 | A decision insert that does not lock the action still commits beside a reader. This demonstrates the residual and is not a closure |
| A2G2-032 | A connection returned to the pool is still the billing login. A leftover `SET ROLE` fails the checkout |
| A2G2-033 | `documents.documents.owner_company_id` different from the evidence owner denies |
| A2G2-034 | A carrier whose tenant is the operating tenant settles a shipment whose tenant differs, through the active slot or participant key |
| A2G2-035 | `FOR KEY SHARE` on a document does not block an ordinary status update |
| A2G2-036 | `FOR SHARE` on that document blocks the status update until the reader transaction ends |
| A2G2-037 | A decision insert that takes `FOR NO KEY UPDATE` on the action waits for the reader's `FOR SHARE` |
| A2G2-038 | After that wait, the reader or the writer uses the row version returned by the locking statement, not a snapshot taken before the wait |
| A2G2-039 | `has_table_privilege` and function privilege checks show the billing login is not superuser, not `BYPASSRLS`, not a member of `freight` or the migration role, and cannot `SET ROLE` to them |
| A2G2-040 | The billing login's privilege on `transport.pod_completed_delivery_evidence_exists` is false |
| A2G2-041 | An explicit revocation (denied status, `deleted_at`, non-completed intent, inactive revision, or a newer decision) removes current eligibility and leaves the evidence row as history |
| A2G2-042 | A new `document_versions` row without that revocation leaves the pinned evidence eligible |
| A2G2-043 | An owner, uploader, or shipper relationship that is not the snapshot buyer or the execution carrier is denied |
| A2G2-044 | With the flag on, each of the five paths denies when the context has no recheck |
| A2G2-045 | The billing login can still run the legacy billing writes and the flag-off shipment, document, and actor reads |

## GRANT-018, GRANT-019, GRANT-020

From `docs/architecture/cp02b-r1/SECURITY_TEST_MATRIX.md` and `docs/architecture/cp02b-r1/b1/DOCUMENT_WRITE_AUTHORITY.md`:

- GRANT-018 is the authorized POD HTTP intent, content, and complete flow, then financial closeout on `pod_delivery_action_evidence`. A2G2-030 does not perform that HTTP flow and does not mark GRANT-018 passed. Agent A still owns the e2e grant path.
- GRANT-019 is zero document, version, file, attachment, ledger, idempotency, evidence, and object writes on a denied document operation. A2G2-020 covers the billing analogue only: zero settlement, item, link, and close. It does not claim the document-service effects.
- GRANT-020 is an authorization or resource change before the write. A2G2-012 and A2G2-013 are the billing evidence form of that idea. They do not claim GRANT-020 passed.

`services/document-service/internal/http/grant_matrix_test.go` already refuses to mark GRANT-018 or GRANT-020 passed from document-service fixtures.

## Stage assignment

The assertions above are unchanged and not executed. The stage that is responsible for each one is listed in `A2G2_0_1B1_IMPLEMENTATION_CONTRACT.md`. A2G2-0.1C is the stage that runs the full set. No row in this file is a pass.
