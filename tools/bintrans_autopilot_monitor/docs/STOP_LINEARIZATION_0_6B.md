# STOP linearization and monetary cap — 0.6B

The linearization point is `adapter.dispatch`. For `GitHubDispatchAdapter` that call performs the workflow_dispatch POST. Before that call, STOP cancels the reservation (`CANCELLED_BEFORE_DISPATCH`) and no adapter call is made. After the call has been entered, a STOP or a lost response moves the row to `DISPATCH_UNKNOWN`, blocks the campaign, and keeps the reserved minutes. That is not a provider cancellation and it is not a successful dispatch.

`PREVENT_NEW_DISPATCH` is the local stop and recovery gate. `CANCEL_EXISTING_EXECUTION` needs a separate provider cancellation principal and is not configured. `RECONCILE_UNKNOWN_OUTCOME` stays conservative: an unknown acknowledgement is not retried and is not treated as unused budget.

`provider_billed=True` is rejected with `provider_cap_unproven`. Reserved minutes are an internal time budget, not a provider monetary limit. `PROVIDER_MONETARY_CAP_ENFORCED=NO`. `RealGitHubTransport` still raises `real_transport_disabled`.

Restoring any ledger copy sets `recovery_state=RECOVERY_REQUIRED` and blocks new reservations until a controller release with known external state. A hash of an older backup does not prove the live ledger. A host administrator who replaces the live file outside `restore_ledger` is outside this contract.
