# Canonical findings

Identifiers are unchanged. Runtime status stays open. Design status is this freeze only.

| ID | Subject | Design | Runtime | Stage | Tests | Activation blocker |
| --- | --- | --- | --- | --- | --- | --- |
| J-DWL-MED-001 | Explicit revocation gap. Document status and a new version are not evidence revocation | `REMEDIATED_PENDING_J` in `EXPLICIT_EVIDENCE_REVOCATION.md` | `NOT_IMPLEMENTED` | DWL-0.1B3 | C-DWL-023, C-DWL-042, C-DWL-043, C-DWL-044 | A2G2 B3 acceptance does not start until the event table and its locks exist |
| J-DWL-MED-002 | Multi-row and transaction-wide writer order | `REMEDIATED_PENDING_J` by one decision per transaction. Lock order alone does not stop a second call. The proposed marker is in `TRANSACTION_MARKER_TRUST_MODEL.md` | `NOT_IMPLEMENTED` | DWL-0.1B2 | C-DWL-013, C-DWL-031, C-DWL-032, C-DWL-040, C-DWL-046, C-DWL-047, C-DWL-048 | The billing reader that depends on the action lock does not activate until the function denies a second call |
| J-DWL-LOW-001 | PR #431 reference metadata | `REMEDIATED_PENDING_J` | not a runtime defect | this publication | none | no |

J-DWL-LOW-001 detail. The discovery paragraph that names head `c2d07cb3b616b52349cd858f342ed82339b5884d` remains the historical read. PR #431 later merged. Accepted head `9cfbaedfa94d4bb7a029838e6c276d093ab97531` is a parent of main `add9272dddc1b48115b5cc2341f6f0855b4c5bfb`. This branch contains that main by merge commit `22c5b0dc9f48d91f1cc3c972ce9b42840d482b46`. The historical sentence was not replaced. These design statuses are not an independent J close.

`RUNTIME_FINDINGS_CLOSED=NO`.
