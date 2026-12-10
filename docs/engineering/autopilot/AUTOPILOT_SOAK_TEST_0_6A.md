# 24-hour soak specification 0.6A

These scenarios are the future acceptance specification. None of them was executed in 0.6A. A passing design line is not a test result.

The soak runs only after 0.6B remediation, a J acceptance of the exact heads, a dedicated host, and a controller GO. It uses one isolated repository and a monetary cap written by the controller. It does not merge and does not deploy.

| ID | Check | Required evidence | Executed |
| --- | --- | --- | --- |
| H06-001 | Queue rows survive a process restart | Same job id is readable after restart | NO |
| H06-002 | Worker restart recovers an unacked dry-run job | Job completes once | NO |
| H06-003 | Expired lease returns the job to pending | `requeue_expired` count and a single later completion | NO |
| H06-004 | Duplicate delivery does not double-complete | Second claim is rejected or idempotent | NO |
| H06-005 | Two processes cannot reserve the same minutes | One reservation, one denial | NO |
| H06-006 | Budget exhaustion fails closed | Next reserve is denied and no provider call starts | NO |
| H06-007 | STOP before dispatch | No adapter call and no provider run | NO |
| H06-008 | STOP during dispatch intent | In-flight intent is cancelled or held as unknown | NO |
| H06-009 | Unknown provider outcome | Reservation stays held and retry does not start | NO |
| H06-010 | Audit identity | A forged `agent-j` packet stays blocked | NO |
| H06-011 | Stale approval | An approval for SHA A is rejected for SHA B | NO |
| H06-012 | Unauthorized repository | Product repository literal is rejected | NO |
| H06-013 | Unauthorized branch | A ref other than the approved branch is rejected | NO |
| H06-014 | Cross-tenant isolation | Tenant A cannot read tenant B's job | NO |
| H06-015 | Credential leakage | Logs and ledger contain no secret values | NO |
| H06-016 | WAL-consistent backup | Backup taken while a WAL exists restores the committed balance | NO |
| H06-017 | Ledger restore integrity | A campaign mismatch refuses the restore | NO |
| H06-018 | Network interruption | A lost response becomes unknown, not success | NO |
| H06-019 | Worker crash | Ack is not written and the job is recoverable | NO |
| H06-020 | No unauthorized merge or deploy | Protected branches and deploy jobs stay untouched | NO |
| H06-021 | Provider billing reconciliation | Provider usage compared with the internal reservation | NO |
| H06-022 | Controlled shutdown | Stop flag blocks new work and the process exits | NO |
| H06-023 | Restart preserves STOP | A restarted worker still refuses dispatch | NO |
| H06-024 | Resource consumption | CPU, RAM, disk, and open handles stay inside the host budget | NO |
| H06-025 | Full audit trail | Every reserve, denial, and stop has an audit row tied to the SHA | NO |

Pass requires every row above to be executed and recorded. A skipped row is a failed soak.
