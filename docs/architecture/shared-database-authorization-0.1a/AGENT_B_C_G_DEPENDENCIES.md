# Agent B / C / G dependency notes

Canonical post-R1 packages: `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md` and `CONSOLIDATED_FINDINGS_REGISTER.md`.

## References

| Ref | Value |
| --- | --- |
| PR436 previous HEAD | `5f7dc74f…` |
| PR435 PREVIOUS_REFERENCE | `f3caccb0…` |
| PR435 REVIEWED_REFERENCE | `229e75e8…` (seven B1A docs byte-identical to previous) |
| CURRENT_MAIN | `3526c788…` (PR437; H pending) |

## Agent B

`DOCUMENT_GRANT_COMPATIBLE_AS_PROFILE_ONLY`. Non-expansion preserved. Ownership ≠ actor authority. `write_grant_spent` ≠ shared scoped grant. DIRECT_SQL residual open. GRANT-018 OPEN; 019 PARTIAL; 020 OPEN. Object-storage effects outside SQL atomicity.

## Agent C

Direction compatible; DWL addendum required. Findings C-SDA-MED-001..003, C-SDA-LOW-001 remediated in design docs. Canonical J-DWL-R2 mapping retained. Global lock order pending C confirmation.

## Agent G

Billing compatibility complete with remediation. Findings G-SDA-MED-001..004, G-SDA-LOW-001 remediated in design docs. B1B-1 independent. J-B1A-MED-003 remains open.
