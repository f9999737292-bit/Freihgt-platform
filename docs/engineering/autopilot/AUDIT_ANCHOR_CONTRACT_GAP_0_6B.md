# Audit anchor contract gap — 0.6B

AP04A-J-003 stays open. The local audit journal is an append-only hash chain inside one process. A shorter valid prefix, a rebuilt chain, or a replaced file still verifies as whatever bytes are present. A worker that can read an HMAC key can also rewrite that chain, so a local HMAC is not an external anchor.

The trust-storage ADR still requires a decision before an append-only tip that the worker cannot rewrite. This recovery does not add that store, a database role split, or a production reviewer identity. `SyntheticTrustRoot` is a test fixture. A matching signature records reviewer acceptance for one repository, HEAD, task, and action scope. It does not authorize merge, deploy, or paid automation, and the worker and supervisor do not import the signer.

Controller authorization remains a separate signature on the same approval. A display name such as `agent-j` is not a credential.
