# Canonical findings register R3

This register restores the identifiers from the Controller's canonical list for the Agent J R1 review of PR #431. The R1 review body was not available in this working environment. This document does not claim an independent reading of that body, and it does not invent a review comment id or an audit artifact URL.

Audit references supplied by the Controller:

| Item | Value |
| --- | --- |
| PR | #431 |
| R1 reviewed head | `9f6077124ed2265fa33d64cac03c145c3ea3f6b7` |
| R1 CI run | `47674317642` |
| R2 reviewed head | `4e56aa55334ae5b79cf00e95b94a5d911d0fcd0f` |
| R2 CI run | `47677710672` |
| Identifier source | Controller task `COMMERCIAL-MVP-CP02B-A2G2-ARCHITECTURE-TRACEABILITY-CLOSEOUT-R3` |

The R2 threat-model paragraph that assigned `J-A2G2-HIGH-001` to the `FOR KEY SHARE` correction was wrong. That correction remains `ARCH_CORRECTION=KEY_SHARE_NON_KEY_UPDATE_CONFLICT`. It is not a renamed finding. The lock matrix in `LOCK_COMPATIBILITY_MATRIX.md` stays as frozen in R2.

`DESIGN_REMEDIATED` means the control is specified. `RUNTIME_OPEN` means the control is not in the database or the billing process. No row below is `RUNTIME_CLOSED`.

## J-A2G2-HIGH-001

- Original finding: the shared `freight` database login bypasses restricted billing privileges.
- Original severity: HIGH.
- Original evidence reference: `000103` records that login `freight` remains the shared login and can bypass grants. Billing still uses that session. The R2 privilege document describes the dedicated login and does not create it.
- Design remediation: Decision 005. A dedicated `LOGIN` with the attributes in `CONTROLLER_DECISIONS_0_1A_R2.md`. No membership in `freight` or the migration owner. No superuser. No `BYPASSRLS`.
- Runtime remediation required: create that login, grant only the accepted legacy privileges, and point the billing pool at it. Not done.
- Responsible implementation stage: A2G2-0.1B1 Dedicated Billing Login and Legacy Privileges.
- Required acceptance tests: B1-001..B1-009, B1-014, B1-018, and A2G2-022, A2G2-024, A2G2-032, A2G2-039, A2G2-040, A2G2-045. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-MED-001

- Original finding: a decision `INSERT` without the shared action lock creates a phantom authorization window.
- Original severity: MED.
- Original evidence reference: `transport.validate_pod_requirement_decision_insert` selects `transport.transport_execution_actions` with no lock mode. `PODRequirementRepository` does not insert. Integration tests insert decisions directly.
- Design remediation: Decision 002 and the shared writer protocol in `CONTROLLER_DECISIONS_0_1A_R2.md`. The writer takes `FOR NO KEY UPDATE` on the action after the execution and revision locks. The reader holds `FOR SHARE`. A post-wait read uses the locked row, not an earlier snapshot.
- Runtime remediation required: the insert trigger or every writer must take that lock. `DECISION_WRITER_RUNTIME_IMPLEMENTATION_ALLOWED` stays no in this documentation change.
- Responsible implementation stage: A2G2-0.1B2 Shared Writer Lock Contract and SQL Authority.
- Required acceptance tests: A2G2-013, A2G2-031, A2G2-037, A2G2-038. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-MED-002

- Original finding: a legitimate cross-tenant carrier cannot load shipment context through the actor-tenant-filtered query.
- Original severity: MED.
- Original evidence reference: `FreightSettlementRepository.LoadShipmentContext` and `GetShipmentStatus` filter `transport.shipments.tenant_id` to the actor tenant.
- Design remediation: Decision 004. The protected path loads the shipment by id inside the definer and admits the carrier only through `transport.transport_execution_active_shipments` or the participant key, plus `operating_tenant_id` and `carrier_company_id`. Unknown and unauthorized shipments share `POD_AUTHORITY_DENIED`.
- Runtime remediation required: the protected path must stop using those two queries. The queries remain for flag-off.
- Responsible implementation stage: A2G2-0.1B2 for the function, then A2G2-0.1B3 Five-Path Transactional Billing Integration for the call sites.
- Required acceptance tests: A2G2-002, A2G2-034. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-MED-003

- Original finding: `SECURITY DEFINER` predicate and privilege-boundary risks.
- Original severity: MED.
- Original evidence reference: `transport.pod_completed_delivery_evidence_exists` is `SECURITY DEFINER` and is granted to `shipment_runtime` only. The R2 function contract for `billing.pod_financial_authority` is text, not a created function.
- Design remediation: conditional approval in Decision 006 and the function contract. `search_path = pg_catalog`, qualified names, no dynamic SQL, `REVOKE ALL FROM PUBLIC`, `EXECUTE` only for the billing login, no `EXECUTE` of the `000108` function, no read of the write-grant tables. The owner is the migration role. The billing login is not the owner.
- Runtime remediation required: create that function in A2G2-0.1B2 after the login exists. B1 does not create it.
- Responsible implementation stage: A2G2-0.1B2, after A2G2-0.1B1.
- Required acceptance tests: A2G2-021, A2G2-022, A2G2-023, A2G2-040, B1-006..B1-009. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-LOW-001

- Original finding: an unbound repository context skips the protected Recheck.
- Original severity: LOW.
- Original evidence reference: the five repository methods run Recheck only when the context already carries it. `pod_bind.go` discards the querier.
- Design remediation: with the flag on, each of the five paths fails closed when the context has no recheck.
- Runtime remediation required: that fail-closed check in the five methods.
- Responsible implementation stage: A2G2-0.1B3.
- Required acceptance tests: A2G2-044. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-LOW-002

- Original finding: the legacy `HasPOD` query ignores document status.
- Original severity: LOW.
- Original evidence reference: `LoadShipmentContext` uses `EXISTS` on `documents.documents` for `document_type = 'POD'` and `deleted_at IS NULL`, with no status predicate.
- Design remediation: that query remains the flag-off proof. It cannot satisfy a mandatory protected action. Protected eligibility uses the status allowlist.
- Runtime remediation required: the protected proof path must ignore this boolean for mandatory evidence.
- Responsible implementation stage: A2G2-0.1B3.
- Required acceptance tests: A2G2-014, A2G2-025, A2G2-026. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-LOW-003

- Original finding: empty and unknown document statuses are accepted.
- Original severity: LOW.
- Original evidence reference: `terminalDocument` in `services/billing-register-service/internal/podguard/gate.go` accepts a status that is not one of the three terminal values, including an empty status.
- Design remediation: the protected allowlist is `DRAFT`, `READY_FOR_SIGNING`, `SIGNING_IN_PROGRESS`, `SIGNED`, `SENT_TO_OPERATOR`, `ACCEPTED`. Empty, unknown, and any other string deny.
- Runtime remediation required: replace that default in the protected evaluation, and enforce the same allowlist in the definer.
- Responsible implementation stage: A2G2-0.1B2 for the function predicate, A2G2-0.1B3 for the gate used by the five paths.
- Required acceptance tests: A2G2-006, A2G2-007. Not executed.
- Current design status: DESIGN_REMEDIATED.
- Current runtime status: RUNTIME_OPEN.
- Activation blocker classification: RUNTIME_ACTIVATION_BLOCKER.

## J-A2G2-LOW-R2-001

- Original finding: architecture documentation carried incorrect audit-source metadata.
- Original severity: LOW.
- Original evidence reference: the R2 threat model mapped `J-A2G2-HIGH-001` to the `FOR KEY SHARE` correction and described the other identifiers from the R2 task wording rather than from this register. It also said the review body was absent and then treated that reconstruction as the finding list.
- Design remediation: this register. The `FOR KEY SHARE` item is recorded only as `ARCH_CORRECTION=KEY_SHARE_NON_KEY_UPDATE_CONFLICT`.
- Runtime remediation required: none. This is documentation.
- Responsible implementation stage: this R3 documentation change. No B-stage code.
- Required acceptance tests: none. A targeted traceability check reads this register against the Controller list.
- Current design status: DESIGN_REMEDIATED by this document.
- Current runtime status: NOT_A_RUNTIME_FINDING.
- Activation blocker classification: DOCUMENTATION_ONLY.

## Architecture correction, not a finding

`ARCH_CORRECTION=KEY_SHARE_NON_KEY_UPDATE_CONFLICT`. `FOR KEY SHARE` does not conflict with an ordinary non-key `UPDATE`. The frozen reader lock is `FOR SHARE`. Proof is A2G2-035 and A2G2-036 in A2G2-0.1C, after the locks exist in A2G2-0.1B2. Those tests are not executed. This correction does not replace `J-A2G2-HIGH-001`.
