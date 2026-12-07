# Implementation decomposition

These stages are a proposal. `READY_FOR_IMPLEMENTATION=NO_PENDING_CONTROLLER`. None of them is authorized by this freeze.

| Stage | Scope | Depends on | Migration order | Rollback |
| --- | --- | --- | --- | --- |
| DWL-0.1B1 | Dedicated shipment login and the copied legacy grants. No decision `INSERT` | Role-separation decision. Does not wait for Agent G's login | First. No decision-table rewrite | Drop the login after the process is back on the previous identity. No decision rows to undo |
| DWL-0.1B2 | Restricted writer function, owner-only transaction marker, `MAX+1`, active-revision check for new `KNOWN`, `EXECUTE` only | B1 login. Separate security review of `SECURITY DEFINER` | After B1. Before any product caller and before Agent G enables the reader | `REVOKE EXECUTE`, drop the function and the marker table, leave `000098` checks in place |
| DWL-0.1B3 | Explicit evidence revocation and supersession events | B2 is not required for the table, but C-007 blocks B3 acceptance. Document-service status behavior stays | After the security review. No shared number with the writer function | Drop the event table. Evidence rows were never updated. Old settlements stay |
| DWL-0.1C | C-DWL-001 through C-DWL-045 on a disposable database | B1, B2, and B3 | After those migrations | Tests only |

Agent G, from the unmerged PR #431 head `9cfbaedfa94d4bb7a029838e6c276d093ab97531`, already names:

| Agent G stage | Relationship to this proposal |
| --- | --- |
| A2G2-0.1B1 | Dedicated billing login. Independent of the shipment login. Neither login is a member of the other or of `freight` |
| A2G2-0.1B2 | Billing reader `FOR SHARE` and the fresh decision read. Starts only after DWL-0.1B2 is migrated. Uses the global order in `GLOBAL_TRANSACTION_LOCK_ORDER.md` |
| A2G2-0.1B3 | Five-path billing integration. Acceptance waits on DWL-0.1B3 because of decision C-007 |
| A2G2-0.1C | Full billing acceptance. Does not replace DWL-0.1C |

PR #431 is not edited. Its stage names are a reference, not a merged contract.

Agent A remains the gateway mint path, which stays fail-closed while the shipment flag is false. GRANT-018 is not part of DWL-0.1B2. Agent B remains the document status update. That update is `FOR NO KEY UPDATE` on `documents.documents` and conflicts with Agent G's document `FOR SHARE`. It does not insert a POD requirement decision and it does not write the proposed revocation event until B3 assigns that owner.
