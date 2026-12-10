# Decision writer acceptance matrix

C-DWL-001 through C-DWL-045 are a future test specification. None of them is executed as runtime acceptance. `C_DWL_001_045_MATRIX_DEFINED=YES`. `READY_FOR_IMPLEMENTATION=NO_PENDING_CONTROLLER`.

C-DWL-026 through C-DWL-035 are assigned by this freeze to the open design items from head `23abd927`. The repository and PR #432 contained no earlier list with those ids. C-DWL-036 through C-DWL-045 are the additional cases named by the freeze task.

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

Passing C-DWL-007, C-DWL-008, C-DWL-009, C-DWL-015, C-DWL-019, C-DWL-021, and C-DWL-022 is partly already true of main. They stay in the future matrix so the implementation re-proves them after the writer function exists. This document does not record a test run for them.

| ID | Future assertion | Not a pass |
| --- | --- | --- |
| C-DWL-026 | A new `KNOWN` decision is rejected when the locked revision is not `ACTIVE` | Decision C-002. The current trigger does not check `status` |
| C-DWL-027 | The stored version is max plus one after the action lock. A caller-supplied version is not stored | Decision C-003 |
| C-DWL-028 | An expected current version that is not the locked max rolls the transaction back | No expected-version column exists today |
| C-DWL-029 | The same idempotency key and the same request hash return the stored command result | Uses `transport.transport_execution_commands`. Not wired to decisions |
| C-DWL-030 | The same key with a different hash or a different command name is denied | Unique key is `(operating_tenant_id, idempotency_key)` |
| C-DWL-031 | A second writer call in the same transaction is denied before it locks another action | Requires the proposed owner-only marker. A document rule is not this test |
| C-DWL-032 | `40P01` aborts the transaction. The retry is a new transaction and does not double-insert | Specified. Not run |
| C-DWL-033 | A billing path that already knows the register id locks that register before any execution | Current close helper can lock the register. IncludeInRegister does not start that way |
| C-DWL-034 | IncludeInRegister does not update an existing register after it holds an execution lock | Current `ON CONFLICT DO UPDATE` can do that after recheck |
| C-DWL-035 | A historical `UNKNOWN` row without a revision remains valid and is not rewritten | Allowed by `000098` lines 61–68 |
| C-DWL-036 | The runtime login's direct `INSERT` is denied | Future privilege. `shipment_runtime` already lacks `INSERT` |
| C-DWL-037 | A caller tenant that is not the locked execution tenant is denied with `POD_REQUIREMENT_WRITER_DENIED` | Not implemented |
| C-DWL-038 | A caller company that is not `carrier_company_id` on the locked execution is denied with the same code | Not implemented |
| C-DWL-039 | The login cannot `SET ROLE` to `freight` or `freight_migrations`, and cannot `ALTER` or disable triggers | The login does not exist |
| C-DWL-040 | Several decisions are not written by several calls. The one allowed call locks execution, then revision, then action | B2 shape |
| C-DWL-041 | Two transactions generating a version for one action serialize on the action lock and keep unique increasing versions | Unique key exists. The lock does not |
| C-DWL-042 | An explicit revocation event prevents a new protected financial authorization | Event table does not exist |
| C-DWL-043 | Superseded evidence is denied for a new protected write | Not stored |
| C-DWL-044 | A settlement row keeps its historical evidence id after a later revocation or supersession | No such write exists to prove |
| C-DWL-045 | The dedicated login still runs the authorized legacy shipment statements and fails the new denials | Login does not exist |
| C-DWL-046 | A forged transaction marker, or a caller-supplied transaction id, does not authorize a second decision | Marker table does not exist. A GUC is not this test |
| C-DWL-047 | Resetting a session variable inside the transaction does not clear the database marker | Same |
| C-DWL-048 | A pooled connection does not carry the previous transaction's marker into the next checkout | Same |
| C-DWL-049 | A role without `EXECUTE` cannot call the definer. `current_user` inside the function is not accepted as the caller | Function does not exist |
| C-DWL-050 | A caller-supplied tenant or company that does not match the locked execution is denied | Not implemented |
| C-DWL-051 | The same command key with a different payload does not insert a second decision | Command table does not store decisions |
| C-DWL-052 | Two concurrent function calls for one action produce one increasing version sequence | Not implemented |
| C-DWL-053 | After `40P01`, rollback leaves no decision, and one retry in a new transaction inserts once | Not implemented |
