# Canonical findings

Identifiers are unchanged. Runtime status stays open. Design status is this freeze only.

| ID | Subject | Design | Runtime | Stage | Tests | Activation blocker |
| --- | --- | --- | --- | --- | --- | --- |
| J-DWL-MED-001 | Explicit revocation gap. Document status and a new version are not evidence revocation | `CLOSED_IN_DESIGN` by `EXPLICIT_EVIDENCE_REVOCATION.md` | `NOT_IMPLEMENTED` | DWL-0.1B3 | C-DWL-023, C-DWL-042, C-DWL-043, C-DWL-044 | A2G2 B3 acceptance does not start until the event table and its locks exist |
| J-DWL-MED-002 | Multi-row and transaction-wide writer order | `CLOSED_IN_DESIGN` by one decision per transaction, enforced by a proposed owner-only transaction marker, and by execution-then-revision-then-action inside that single call | `NOT_IMPLEMENTED` | DWL-0.1B2 | C-DWL-013, C-DWL-031, C-DWL-032, C-DWL-040 | The billing reader that depends on the action lock does not activate until the function denies a second call |
| J-DWL-LOW-001 | PR #431 reference metadata | `CLOSED_IN_DOCS` | not a runtime defect | this freeze | none | no |

J-DWL-LOW-001 detail. The discovery paragraph that names head `c2d07cb3b616b52349cd858f342ed82339b5884d` remains the historical read. The freeze started with PR #431 OPEN DRAFT at `9cfbaedfa94d4bb7a029838e6c276d093ab97531`. Before publication, that pull request merged and `origin/main` became `add9272dddc1b48115b5cc2341f6f0855b4c5bfb`. The historical sentence was not replaced. The branch was not resynced.

`RUNTIME_FINDINGS_CLOSED=NO`.
