# CP-02B R1 — Security test matrix

Mandatory acceptance IDs for implementation PRs (not executed by this docs publication).

| ID | Assertion |
|----|-----------|
| GRANT-001 | Valid grant → write succeeds once |
| GRANT-002 | Missing grant → deny, zero effects |
| GRANT-003 | Invalid signature → deny |
| GRANT-004 | Expired grant (beyond skew) → deny |
| GRANT-005 | Wrong issuer → deny |
| GRANT-006 | Wrong audience → deny |
| GRANT-007 | Foreign tenant → deny |
| GRANT-008 | Foreign company / membership miss → deny |
| GRANT-009 | Wrong subject → deny |
| GRANT-010 | Resource substitution (URL/body vs grant/pins) → deny |
| GRANT-011 | Operation substitution → deny |
| GRANT-012 | Replay spent jti → idempotent same binding OR conflict; no second business effect |
| GRANT-013 | Revoked membership → no new grant; complete path denied |
| GRANT-014 | Identity/membership unavailable → fail-closed |
| GRANT-015 | Shipment authority unavailable → fail-closed |
| GRANT-016 | Direct document-service bypass without grant → deny |
| GRANT-017 | Signing recovery remains denied |
| GRANT-018 | Authorized POD HTTP E2E intent/content/complete; financial closeout via `pod_delivery_action_evidence` |
| GRANT-019 | Denied operation has zero business effects |
| GRANT-020 | Authz/resource change before write → deny |

Additional required negatives: unknown `alg`/`kid`; gateway cannot mint POD ops; shipment cannot mint document ops; document cannot sign; Idempotency-Key fingerprint conflict → 409.
