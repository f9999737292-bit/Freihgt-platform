# Agent B / C / G dependency notes (R2)

Canonical packages: `DEPENDENCY_ALIGNMENT_AND_REVIEW_PACKAGES.md`, `CONSOLIDATED_FINDINGS_REGISTER.md`.  
**C and G must review the same local R2 HEAD.**

## References

| Ref | Value |
| --- | --- |
| R1 | `3d3d302b…` |
| Remote PR436 | `5f7dc74f…` |
| CURRENT_MAIN | `3526c788…` (PR437 Controller accepted) |
| PR435 REVIEWED | `229e75e8…` |

## Agent B

Document profile only; non-expansion; ownership ≠ actor; GRANT-018/019/020; object-storage boundary.

## Agent C

R1 partial accept → R2 follow-up: MED-004/005, LOW-002, bidirectional SAVEPOINT, marker-before-action, register conflict retry, privileges, cleanup. Canonical J-DWL-R2 mapping (not stale UNVERIFIED). `J-B1A-MED-003` OPEN.

## Agent G

Same R2 lock graph as C; include-in-register vs close; EXECUTE-only; buyer/carrier preserved.
