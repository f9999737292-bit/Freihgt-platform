# Implementation decomposition

These stages are a proposal. `READY_FOR_IMPLEMENTATION=NO_PENDING_CONTROLLER`. None of them is authorized by this freeze.

| Stage | Scope | Depends on | Migration order | Rollback |
| --- | --- | --- | --- | --- |
| DWL-0.1B1 | Dedicated shipment login and the copied legacy grants. No decision `INSERT` | Role-separation decision. Does not wait for Agent G's login | First. No decision-table rewrite | Drop the login after the process is back on the previous identity. No decision rows to undo |
| DWL-0.1B2 | Restricted writer function, owner-only transaction marker, `MAX+1`, active-revision check for new `KNOWN`, `EXECUTE` only | B1 login. Separate security review of `SECURITY DEFINER` | After B1. Before any product caller and before Agent G enables the reader | `REVOKE EXECUTE`, drop the function and the marker table, leave `000098` checks in place |
| DWL-0.1B3 | Explicit evidence revocation and supersession events | B2 is not required for the table, but C-007 blocks B3 acceptance. Document-service status behavior stays | After the security review. No shared number with the writer function | Drop the event table. Evidence rows were never updated. Old settlements stay |
| DWL-0.1C | C-DWL-001 through C-DWL-045 on a disposable database | B1, B2, and B3 | After those migrations | Tests only |

PR #431 is merged. Its files now live under `docs/architecture/cp02b-r1/a2g2/` on main `add9272dddc1b48115b5cc2341f6f0855b4c5bfb`. This publication does not edit them. The merged text still names one stage, A2G2-0.1B1. The Controller has since split the next billing work as follows. That split is recorded here only. It adds no runtime requirement.

| Controller stage | What Agent G is doing | What this writer contract requires |
| --- | --- | --- |
| A2G2 B1A Legacy Query Authority Freeze | In progress in parallel. Freezes the queries the billing login may keep | No new shipment grant. The shipment writer does not depend on B1A finishing |
| A2G2 B1B Dedicated Billing Role | The login planned in the merged B1 contract | A different login from the shipment login. Neither is a member of `freight` or of the other |
| A2G2 B1C Connection Pool Identity | The billing connection must not keep another role's session state | The shipment marker must not be session state either. See `TRANSACTION_MARKER_TRUST_MODEL.md` |
| A2G2 B2 Shared Writer and Reader Authority | Reader `FOR SHARE` and the fresh decision read | Starts only after DWL-0.1B2. Order is `GLOBAL_TRANSACTION_LOCK_ORDER.md` |
| A2G2 B3 Five-Path Financial Integration | The five billing writes | Acceptance waits on DWL-0.1B3 because of decision C-007 |

Agent A remains the gateway mint path, which stays fail-closed while the shipment flag is false. GRANT-018 is not part of DWL-0.1B2. Agent B remains the document status update. That update is `FOR NO KEY UPDATE` on `documents.documents` and conflicts with Agent G's document `FOR SHARE`. It does not insert a POD requirement decision and it does not write the proposed revocation event until B3 assigns that owner.
