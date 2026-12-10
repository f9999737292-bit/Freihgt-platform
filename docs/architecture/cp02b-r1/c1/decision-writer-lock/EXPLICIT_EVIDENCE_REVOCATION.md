# Explicit evidence revocation

J-DWL-MED-001 design. No table, migration, or document-service change is made. `CONTRACT_GAP=YES` on this main: `documents.pod_delivery_action_evidence` is immutable (`000099` lines 115–128), and nothing records an explicit revocation or a required supersession pointer.

## Events that are not the same

| Event | What it is on this main | Effect on a new protected financial write |
| --- | --- | --- |
| `DOCUMENT_CANCELLED` | `documents.documents.document_status` | `000108` already treats `CANCELLED` as not present. This is document status, not an evidence-row update |
| `DOCUMENT_ARCHIVED` | same status column | Same. Not a supersession of the evidence row |
| `DOCUMENT_VERSION_ADDED` | a new `documents.document_versions` row | Not revocation. The pinned file and version remain the evidence fact |
| `EVIDENCE_REVOKED` | not stored | Must deny a new protected authorization. Must not update the evidence row and must not rewrite an old settlement |
| `EVIDENCE_SUPERSEDED` | not stored | The old evidence id is denied for a new protected write. A newer evidence id may be eligible. Old settlements keep the old id |
| `EXECUTION_REVISION_REPLACED` | successor revision and `current_revision_id` | A new `KNOWN` decision must name the active revision. Old decision rows stay. This is not evidence revocation |

`DOCUMENT_REJECTED` is the third status `000108` already excludes. It is grouped with cancellation and archive as document status, not as `EVIDENCE_REVOKED`.

## Proposed storage

A later append-only table, name not reserved and number not reserved, owned by the migration role. The evidence row is not updated. Each revocation or supersession is a new event:

- event id
- tenant id copied from the locked evidence row, not from the caller
- evidence id
- event kind `REVOKED` or `SUPERSEDED`
- supersedes event id, null for the first event
- replacement evidence id, required for `SUPERSEDED` and null for `REVOKED`
- reason code
- server actor class `SYSTEM`
- idempotency key and request hash
- created-at time

Current eligibility for a new protected write is: no `REVOKED` or `SUPERSEDED` event for that evidence id, and the document status is still outside `CANCELLED`, `ARCHIVED`, and `REJECTED`. Historical settlement and register rows keep the evidence id they stored. They are not updated when a later event arrives.

The writer of an event locks the evidence row `FOR NO KEY UPDATE` after the authority segment when the billing reader also holds that row `FOR SHARE`. The billing reader reads the latest event in a new statement after that lock. There is no idempotency column on the evidence table. The new table carries the key. That is a proposal, so the idempotency gap stays open until DWL-0.1B3.

The shipment decision function does not write this table. Document cancellation stays in document-service. Activation of A2G2 B3 acceptance is blocked until this contract is implemented. Decision C-007.

Company and tenant isolation match the locked evidence row. A caller-supplied tenant or company that differs is the same uniform deny as the decision writer. Financial audit rows reference the event id. They do not replace the evidence id on old settlements.
