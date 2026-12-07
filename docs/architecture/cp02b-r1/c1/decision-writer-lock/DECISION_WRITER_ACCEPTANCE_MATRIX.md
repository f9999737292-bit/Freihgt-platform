# Decision writer acceptance matrix

C-DWL-001 through C-DWL-025 are a future test specification. None of them is executed as runtime acceptance in this discovery. `C_DWL_001_025_MATRIX_DEFINED=YES`. `READY_FOR_IMPLEMENTATION=NO_PENDING_J_AND_CONTROLLER`.

A local disposable PostgreSQL proof of lock compatibility is allowed later and would still not be runtime acceptance. This discovery did not run one. The lock matrix cites the official Table 13.3 instead.

| ID | Future assertion | Discovery observation, not a pass |
| --- | --- | --- |
| C-DWL-001 | An insert that does not take `FOR NO KEY UPDATE` on the action can commit while a reader holds only `FOR SHARE` | The current trigger takes no such lock. `000098` lines 136–139. Architectural counterexample only |
| C-DWL-002 | The reader locks the authoritative action `FOR SHARE` | No billing reader exists. Shipment financial guard locks the execution `FOR UPDATE` and not the action |
| C-DWL-003 | The writer locks that action `FOR NO KEY UPDATE` | Not implemented |
| C-DWL-004 | The writer cannot commit a new decision before the reader commits | True only while a conflicting lock is held. Current `FOR UPDATE` on the execution conflicts with FK `FOR KEY SHARE`. Future `FOR SHARE` does not, until C-DWL-003 exists |
| C-DWL-005 | The reader waits until the writer commits | Future `FOR SHARE` versus `FOR NO KEY UPDATE` |
| C-DWL-006 | The reader reads the decision in a new statement after the wait | Specified in `POST_LOCK_SNAPSHOT_CONTRACT.md`. Not implemented for billing |
| C-DWL-007 | A decision whose execution does not match the stop is denied | `POD_REQUIREMENT_SUBJECT_MISMATCH` already. `000098` lines 148–156 |
| C-DWL-008 | A decision whose revision does not match the execution is denied | `POD_REQUIREMENT_REVISION_MISMATCH` already. Lines 158–167. Active-status recheck is not in the trigger yet |
| C-DWL-009 | A decision whose action is not that `DELIVERY` pin is denied | `POD_REQUIREMENT_SUBJECT_MISMATCH` already. Lines 136–146 |
| C-DWL-010 | Cross-tenant insert is denied | Stop and revision tenant checks exist. There is no RLS and no session-tenant GUC |
| C-DWL-011 | Two inserts of the same action serialize | Future action `FOR NO KEY UPDATE`. Today only the unique version constraint conflicts if both pick the same integer |
| C-DWL-012 | Two inserts of different actions do not block each other on the action row | They still share the execution lock mode. `FOR SHARE` on the execution is compatible |
| C-DWL-013 | A multi-row insert does not invert action lock order | Contract is one row per insert. Not enforced by a statement trigger today |
| C-DWL-014 | Version order stays strictly increasing for one action | Unique triple exists. `max + 1` after the lock is future. Supersedes check applies only when the column is non-null |
| C-DWL-015 | Rollback removes the failed insert and the locks | Ordinary transaction rollback. Already true of PostgreSQL |
| C-DWL-016 | Revision replacement waits or is revalidated | Successor does not lock the revision `FOR SHARE`. Reader `FOR SHARE` would wait on the status update. Not implemented |
| C-DWL-017 | Document owner or status drift does not authorize a stale decision | Document lock is Agent G's `FOR SHARE` on `documents.documents`. Decision lock does not replace it |
| C-DWL-018 | Execution, then revision, then action | Specified. Current command path is execution, then action, then stop, then shipment. It does not lock the revision row |
| C-DWL-019 | `shipment_runtime` cannot disable the trigger | True today because it is not owner and not superuser. It also has no `INSERT` |
| C-DWL-020 | Direct SQL by the runtime role still runs the locking trigger | Future, after `INSERT` is granted and the trigger locks. Owner SQL can still disable triggers |
| C-DWL-021 | `shipment_runtime` cannot `ALTER TABLE` the decision table | No such grant. Owner can |
| C-DWL-022 | Legacy shipment behavior remains when the protected flag is off | `updateStatus` calls the guard only when `podFlow` is set. `shipment_repository.go` lines 523–526. Default flag is false |
| C-DWL-023 | Explicit evidence revocation stays compatible | No evidence revocation table exists. See `FINANCIAL_LIFECYCLE_DEPENDENCY.md` |
| C-DWL-024 | The recheck-to-commit stale window is closed for the billing transaction | Architectural requirement. Billing does not run that transaction today |
| C-DWL-025 | No financial effect is committed from this discovery | Docs only. Flags stay off |

Passing C-DWL-007, C-DWL-008, C-DWL-009, C-DWL-015, C-DWL-019, C-DWL-021, and C-DWL-022 is partly already true of main. They stay in the future matrix so the implementation re-proves them after the trigger gains locks. This document does not record a test run for them.
