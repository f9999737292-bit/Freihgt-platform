# CP-02B R1 — Contract limitations (honest guarantees)

These limitations are normative for reviewers. They do **not** weaken fail-closed deny defaults.

## 1. No cross-service atomicity

Shipment-service proof/mint and document-service verify/spend/mutate run in **independent databases**.  
CP-02B does **not** provide a distributed transaction or instantaneous cross-service revoke.

## 2. Point-in-time authorization

A grant proves authority for **one operation** at mint/verify time.  
Issuance is not standing authority for a later different operation.  
Intent grant never authorizes complete.

## 3. TTL is not a TOCTOU upper bound proof

Max TTL = 60s bounds grant lifetime. It does **not** by itself prove a measured residual TOCTOU window.  
Residual risk is the interval between shipment proof read and document TX commit for that operation; fencing + fresh complete mint mitigate, they do not eliminate, that window.

## 4. File bytes must be verified

Request binding must not hash ambiguous raw multipart frames.  
Actual uploaded bytes are authorized only via verified `content_sha256`, `byte_size`, `upload_intent_id`, and `mime_type` bound into the content/complete grants.

## 5. Persistent transactional replay protection

`jti` spend must be inserted in the **same Postgres transaction** as the business mutation (`documents.write_grant_spent`).  
TTL-only or in-memory replay controls are insufficient for commercial MVP.

## 6. Document create idempotency

Create requires `Idempotency-Key` + persistent `documents.document_create_idempotency`.  
Same key + different request fingerprint → **409**.  
Grant `jti` alone does not cover client retry with a new grant.

## 7. POD / delivery state-machine compatibility

- Path: existing `/internal/v1/pod-action-evidence` intent → content → complete  
- Legacy `/internal/v1/pod-uploads` remains closed  
- No cyclic dependency: delivery ops may progress; **financial closeout** waits for evidence when required  
- Eligibility uses PENDING delivery action + Agent C pins without rewriting the TMS state machine in CP-02B

## 8. Financial closeout evidence

Financial closeout predicate transitions to **`documents.pod_delivery_action_evidence`**.  
Legacy upload-intent / SQL fixture paths are **not** accepted (`A7_LEGACY_BYPASS_ALLOWED=NO`).

## 9. Agent J findings status

Publication of this package and Agent A signoff do **not** close Agent J remarks.  
Closure requires independent Agent J targeted review of the Draft PR HEAD.
