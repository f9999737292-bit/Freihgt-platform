# First paid pilot proposal 0.6A

This is a proposal. It does not reserve money, create a cloud task, or call a provider.

The pilot waits for a separate controller GO. Agent J must accept the exact source and lab heads after they are rebased onto current `main`. AP04A-J-001, J-MON-J-WAL001, and J-MON-J-STOP-TOCTOU are not closed for activation.

## Proposed single run

| Item | Proposal |
| --- | --- |
| Task | One read-only CI classification, or one dry documentation edit on an isolated branch. No product migration. |
| Provider | One provider, chosen by the controller. The implemented offline adapter speaks GitHub Actions workflow dispatch. Cursor Cloud Agents stay out of the first run. |
| Repository | `f9999737292-bit/bintrans-autopilot-security-lab` only. |
| Branch | `refs/heads/main` of that lab repository, pinned to the commit the controller names. |
| Maximum duration | 10 minutes for the job, matching the existing single-job cap. |
| Maximum internal reservation | 11 minutes: 10 job minutes plus 1 overhead. Campaign cap stays 60. Concurrent runs stay 1. |
| Maximum money | Unset. The controller must write the monetary cap before any GO. This document authorizes `$0`. |
| Controller approval | A new GO that names the repository, SHA, actor id, campaign id, and dispatch id. |
| J acceptance | A new report on the rebased heads. The R5 verdict is not an acceptance of a paid run. |
| Stop before start | `AUTOPILOT_EMERGENCY_STOP` must be the deny value until the GO, then set to the explicit allow value only for that run. |
| Success | One `workflow_dispatch`, attempt 1, actor and repository ids match the GO, SHA matches, reservation stays held, no second run, no model call. |
| Failure | Any mismatched identity, a second run, a released reservation, or a run in `Freihgt-platform`. The campaign stays blocked. |
| Unknown outcome | Keep the reservation. Do not retry. Reconcile from the provider's run list before another dispatch. |
| Billing reconciliation | Compare the provider usage screen with the internal 11-minute reservation. Internal minutes are not a monetary limit. |
| Evidence | Unfiltered run list, run identity fields, job log showing the SHA guard, ledger row, and the provider billing screen. No secret values. |

## Cost separation

| Layer | What is known |
| --- | --- |
| Internal time budget | 60 minutes per monitor campaign on the unmerged gate. Product cents budget on `main` is 0. |
| Provider money | GitHub billing API returned HTTP 404 on 2026-12-07. The account is GitHub Free because private branch protection requires Pro. A previous controller decision recorded `$12` included compute and `$0` additional budget. That screen was not re-read. |
| Maximum external cost | Not technically capped by the repository. A Free plan can block additional spend only when GitHub has no payment method. That block was not re-proved. |
| Billing visibility | Actions billing endpoint is unavailable to the current token. |
| Cancellation | GitHub run cancellation exists as an API. No separate cancel credential was created. Cursor cancellation was not tested. |

Do not treat the SQLite reservation as a provider invoice limit.
