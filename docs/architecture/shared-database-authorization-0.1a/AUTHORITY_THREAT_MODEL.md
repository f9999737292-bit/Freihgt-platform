# Authority threat model

## Actors

| Actor | Intent / capability | Must not gain |
| --- | --- | --- |
| Unauthenticated external caller | Forge headers/tokens | Any protected SQL or grant |
| Authenticated application actor | Legitimate scoped work | Cross-tenant/company expansion |
| Cross-tenant actor | Use valid credentials of tenant A against tenant B objects | Success or existence oracle beyond designed not-found |
| Compromised application process | Code exec in service | Mint/expand grants; broad table DML; SET ROLE to owners |
| Compromised runtime DB credential | Login as service pool user | Actor impersonation; grant table mutation; foreign-tenant writes |
| Direct SQL caller | psql with leaked password | Bypass app middleware |
| Confused deputy | Trick privileged function/owner into acting | Tenant selected by attacker arguments alone |
| Compromised restricted function owner | Own SECURITY DEFINER objects | Outside runtime boundary; not mitigated by this contract alone |
| Trusted migration administrator | Schema changes | Assumed trusted; rotation/audit outside this doc |
| Trusted grant issuer | Mint grants for verified actors | Must not be callable by runtime consumers |

## Explicit non-promises

- No protection against a true database superuser without an independent boundary.
- No acceptance of argument UUID identity as tenant isolation (`ARGUMENT_IDENTITY_RESIDUAL_ACCEPTED=NO`).
- No acceptance of caller-settable GUCs as authority.
- No acceptance that holding a service login proves end-user actor authority.

## Attack classes vs required controls

| Attack | Required control |
| --- | --- |
| Token/grant forgery | Issuer-only signing keys; consumer verify; DB rejects unknown issuer rows |
| Grant expansion | Consumer cannot UPDATE grant scope columns |
| Replay | Atomic consumption / spend identity inside the protected transaction |
| TOCTOU | Re-validate grant inside txn after required locks; post-lock fresh read |
| Direct SQL without grant | Runtime login lacks table DML; only EXECUTE of restricted entrypoints that demand a valid grant |
| Pool reuse | Reset role/session; grants not ambient on connection |
| Confused deputy | Locked server-owned rows supply tenant/company; arguments never select security context |
| System worker abuse | Separate principal; cannot inherit user grant minting or broad financial DML |

## Residual accepted only if Controller later says so

None of the three rejected residuals above. Documented operational residuals (shared `freight` login, historical `shipment_runtime` UPDATE breadth) remain open and block activation until dedicated identities land.
