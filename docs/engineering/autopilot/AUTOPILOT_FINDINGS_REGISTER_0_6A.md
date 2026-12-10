# Canonical Autopilot findings register 0.6A

A finding is closed only when an independent Agent J report accepted the exact fix and the fixed code is on the commit named here. Agent H remediation notes are not closure.

## Required findings

### AP03C1-001

```text
FINDING_ID=AP03C1-001
SEVERITY=MEDIUM
ORIGINAL_SCOPE=PR #320 dry-run worker. One worker instance shared lease-loss state across jobs.
CURRENT_STATUS=CLOSED_ON_MAIN
FIX_COMMIT=e031d90c6306b7e6b1aa0a7621e3be4484e0d8dc
INDEPENDENT_REVIEW_STATUS=J_PASS at 64a5c8d023143568e930b082e70258a6dcbaeaaf before merge
BLOCKS_PAID_PILOT=NO
BLOCKS_24H_WORKER=NO
BLOCKS_24_7_ACTIVATION=NO
```

Current `main` keeps the lease-loss flag in a dict created inside `AutopilotWorker._run_acquired`, not on the worker instance.

### AP03C1-002

```text
FINDING_ID=AP03C1-002
SEVERITY=MEDIUM
ORIGINAL_SCOPE=PR #320 dry-run worker recovery, reviewed together with AP03C1-001.
CURRENT_STATUS=CLOSED_ON_MAIN
FIX_COMMIT=e031d90c6306b7e6b1aa0a7621e3be4484e0d8dc
INDEPENDENT_REVIEW_STATUS=J_PASS at 64a5c8d023143568e930b082e70258a6dcbaeaaf before merge
BLOCKS_PAID_PILOT=NO
BLOCKS_24H_WORKER=NO
BLOCKS_24_7_ACTIVATION=NO
```

The independent review closed this finding on the merged head. This discovery did not reopen the PostgreSQL worker suite.

### AP04A-J-001

```text
FINDING_ID=AP04A-J-001
SEVERITY=HIGH
ORIGINAL_SCOPE=PR #403 audit gate. A caller could submit reviewer="agent-j" and receive a clear decision.
CURRENT_STATUS=REMEDIATED_ON_OPEN_DRAFT_NOT_ON_MAIN
FIX_COMMIT=9a6ec77f639dac0876098e0c5cf16fe5755b0797
INDEPENDENT_REVIEW_STATUS=J_PASS_DRY_RUN_READINESS at 9a6ec77f. Current PR head a068ab6a changes audit_gateway.py after that review and has no new J verdict.
BLOCKS_PAID_PILOT=YES
BLOCKS_24H_WORKER=YES
BLOCKS_24_7_ACTIVATION=YES
```

On the PR branch, `AuditGateway.submit` sets `reviewer_authenticated = False` and returns `_blocked`, including `trust_boundary_absent` and `sha_mismatch`. A forged reviewer name cannot clear the gate. The gate also cannot issue a positive trusted approval, because no trusted reviewer source is wired. The worker and the reviewer are not separate authenticated identities. An approval is stored against a commit SHA, and a different SHA does not reuse it. There is still no proof that a later packet from a real reviewer identity would be accepted only for that exact SHA, because the positive path does not exist.

The same PR head is stale against `origin/main` `329a617e`. The finding stays open for 24/7 activation until the branch is rebased and Agent J reviews that new head.

### J-MON-J-WAL001

```text
FINDING_ID=J-MON-J-WAL001
SEVERITY=HIGH
ORIGINAL_SCOPE=PR #418 SQLite budget ledger. Copying the database file while a WAL was present restored a full budget.
CURRENT_STATUS=CODE_PRESENT_ON_OPEN_DRAFT_NOT_CLOSED
FIX_COMMIT=a953596a0ba1a34b7505dd23ffe7b072faf66e1c
INDEPENDENT_REVIEW_STATUS=NO_EXPLICIT_J_CLOSURE. Later J review left F001 as OPEN_RESIDUAL_HOST_ADMIN.
BLOCKS_PAID_PILOT=YES
BLOCKS_24H_WORKER=YES
BLOCKS_24_7_ACTIVATION=YES
```

`backup_ledger` on PR #418 runs `PRAGMA wal_checkpoint(FULL)` and then the SQLite backup API. That removes the specific incomplete-copy failure that J reproduced. It does not stop a host administrator from replacing the live file with an older consistent snapshot outside `restore_ledger`. The code is not on `main`.

### J-MON-J-STOP-TOCTOU

```text
FINDING_ID=J-MON-J-STOP-TOCTOU
SEVERITY=MEDIUM
ORIGINAL_SCOPE=PR #418. STOP could lose the race after a dispatch intent and before the provider write.
CURRENT_STATUS=MITIGATED_DETECT_ONLY_NOT_CLOSED
FIX_COMMIT=a953596a0ba1a34b7505dd23ffe7b072faf66e1c
INDEPENDENT_REVIEW_STATUS=NO_EXPLICIT_J_CLOSURE. J recorded detect-after-start for the related ref race.
BLOCKS_PAID_PILOT=YES
BLOCKS_24H_WORKER=YES
BLOCKS_24_7_ACTIVATION=YES
```

`BudgetGate._cancel_if_stop_before_call` checks STOP before the adapter call. A window remains before the network write. An already accepted provider job is not cancelled by this process. Restart does not clear a committed emergency-stop file on the product dispatcher, but the monitor campaign stop lives in the ledger and was not soak-tested. Provider cancellation was not provisioned.

STOP classes:

| Class | Current capability |
| --- | --- |
| `PREVENT_NEW_DISPATCH` | Yes for the product dispatcher when the env stop or config stop is set, and for the unmerged monitor gate before the adapter call. |
| `CANCEL_ALREADY_DISPATCHED_TASK` | Not proven. GitHub has a cancel API. No cancel credential exists. Cursor cancellation was not called. |
| `RECONCILE_UNKNOWN_EXTERNAL_EXECUTION` | Product budget controller can mark an unknown outcome. The monitor gate keeps the reservation. Neither path was executed against a live provider. |

## Additional findings

| ID | Current status | Where |
| --- | --- | --- |
| AP04A-J-002, J-004, J-005, J-007, J-008 | Accepted by J at `9a6ec77f` for the dry-run gate. Not on `main`. Current head `a068ab6a` is newer than that review. | PR #403 |
| AP04A-J-003 | Journal still cannot anchor a rebuilt file. J left this incomplete at `9a6ec77f`. Later commits refuse a torn journal and still do not add a trusted anchor. | PR #403 |
| Four LOW findings in the J R2 review | Open as residual. This register does not rename them. | PR #403 at `9a6ec77f` |
| J-MON-R2-M003 | OPEN. Hosted run inventory page 2 was deferred. | PR #418 |
| J-MON-J-F001 | `OPEN_RESIDUAL_HOST_ADMIN` at J R5 review of `af4ec341`. | PR #418 |
| J-MON-J-F003 | `OPEN_BYPASS_NOT_PROVEN`. UI dispatch without a reservation is not prevented on the host. | PR #418 |
| J-MON-J-F005 | `CLOSED_OFFLINE` by J at `af4ec341`. Actor and event checks are not on `main`. | PR #418 |
| J-MON-J-F006 | `CLOSED` by J for the lab fixture binding. The product candidate on the PR still names `Freihgt-platform`. The lab workflow is a separate repository. | PR #418 and lab |
| J-MON-J-R4-001 | `CLOSED` by J at source `af4ec341`. The test count fix is on the PR, not on `main`. | PR #418 |
| J-MON-J-B001 | Policy implemented fail-closed on the PR budget gate. Not on `main`. | PR #418 |

`BYPASS_PREVENTION_HOSTED=NOT_PROVEN`. GitHub Free still cannot enforce branch protection on the private lab repository.
