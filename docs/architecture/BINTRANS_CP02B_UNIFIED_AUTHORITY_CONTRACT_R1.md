# BINTRANS CP-02B — Unified Trusted Document Write Authority Contract R1

**STAGE:** `COMMERCIAL-MVP-CP02B-TRUSTED-WRITE-GRANT-CONTRACT-FREEZE-R1`  
**OWNER:** Agent A (architecture coordinator / format owner)  
**MODE:** CONTRACT_FINALIZATION · ARCHITECTURE_ONLY  
**BASELINE_MAIN:** `7755812522a788e54a123ed01991e8e39f0c1d53`  
**MIGRATION_HEAD_PIN:** `000105` (not advanced by this contract)  
**PREVIOUS_J_VERDICT:** `CONTRACT_REMEDIATION_REQUIRED`  
**THIS_VERDICT:** `CONTRACT_FROZEN_READY_FOR_J`  
**PRODUCT_CODE_CHANGED:** NO  
**MIGRATION_CREATED:** NO  
**IMPLEMENTATION_GO:** NO (requires separate Controller GO)

Independent audit source bundle: `artifacts/cp02b-contract-freeze-r1/`

---

## 0. Remediation closure map (J blockers → R1)

| J blocker / open decision | Controller / R1 resolution |
|---------------------------|----------------------------|
| CF-1 Formal A/B/C reports missing | Absorbed; originals stored under `artifacts/cp02b-contract-freeze-r1/` |
| HF-2 jti not persisted | `REPLAY_PROTECTION=PERSISTENT_TRANSACTIONAL` + migration design `000106` |
| Document.create idempotency gap | `DOCUMENT_CREATE_IDEMPOTENCY=PERSISTENT` + migration design `000107` |
| A2 parent resource | `A2_DOCUMENT_CREATE_PARENT=SHIPMENT_ONLY_INITIAL_SCOPE` |
| A3 signature algorithm | `A3_SIGNATURE_ALGORITHM=ED25519` (supersedes A0.1 HS256 proposal) |
| A4 PLATFORM_ADMIN cross-company | `A4_PLATFORM_ADMIN_CROSS_COMPANY=DEFAULT_DENY` |
| A5 TTL / skew | `MAX_GRANT_TTL_SECONDS=60`, `CLOCK_SKEW_SECONDS=5` |
| A6 orphan cleanup | `A6_ORPHAN_CLEANUP_OWNER=DOCUMENT_SERVICE_AGENT_B` |
| A7 financial closeout | `A7_NEW_POD_FINANCIAL_EVIDENCE=pod_delivery_action_evidence`; `LEGACY_BYPASS_ALLOWED=NO` |
| Dual issuer + verify-only document | Gateway + Shipment separate Ed25519 keys; Document VERIFY_ONLY |
| ERP integration JWT reuse | FORBIDDEN as write grant |

---

## 1. Prior Agent A contract (immutable audit copy)

Full machine block from `COMMERCIAL-MVP-CP02B-TRUSTED-WRITE-GRANT-CONTRACT-0.1` is preserved at:

- `artifacts/cp02b-contract-freeze-r1/cp02b-agent-a-original-contract-0.1.txt`
- Phase 7 absorption: `artifacts/cp02b-contract-freeze-r1/cp02b-agent-a-phase7-absorption.txt`

**R1 supersedes** the following A0.1 provisional choices:

| A0.1 field | A0.1 value | R1 frozen value |
|------------|------------|-----------------|
| GRANT_SIGNATURE_MODEL | HS256 shared secret | **Ed25519** per-issuer keys; alg must be `EdDSA` |
| GRANT_ISSUER | gateway only | **api-gateway** (document ops) **and** **shipment-service** (POD ops); separate issuer identities |
| CREATE parent allowlist | SHIPMENT\|TRANSPORT_ORDER\|RFX_EVENT | **SHIPMENT only** (initial scope) |
| Package path | `documentwritegrant` | **`packages/shared-go/writeauthority`** |
| GRANT_TTL max | 120s | **60s** |
| Replay store | DB or cache | **Persistent transactional Postgres** (`documents.write_grant_spent`) |
| Migration | CONDITIONAL / DEFAULT_NO | **DESIGN YES / IMPLEMENT NO** (000106, 000107 proposed) |

Non-superseded A0.1 invariants remain binding: fail-closed deny baseline from PR #408; no header authority; no document-service grant minting; TTL alone is not replay protection; J-W1.3-M001 must not be imported as grant trust root.

---

## 2. Absorbed Agent B discovery (verification side)

Source: transcript `3f69bc1b-5b8d-46e9-91ad-1838b90ee65e` · `FINAL_VERDICT=READY_FOR_AGENT_A_CONTRACT` · main `77558125`  
Audit extract: `artifacts/cp02b-contract-freeze-r1/cp02b-agent-b-discovery-extract.txt`

**Accepted into R1:**

- Verifier replaces `DenyUnprovenDocumentWrite` only for authorized operations; all other writes stay denied.
- Grant verified **before** handler, PostgreSQL mutation, and object storage.
- Trusted tenant/company/subject/operation/resource come **only from verified grant context** — never from `X-Tenant-ID` / body spoof for writes.
- Authorized document ops (gateway-issued):  
  `document.create`, `document.file.upload`, `document.attachment.create`, `document.attachment.finalize`,  
  `document.ready_for_signing`, `document.cancel`, `document.archive`.
- Signing recovery remains 403 / not grant-enabled.
- Legacy `/internal/v1/pod-uploads` remains closed.
- POD path = `/internal/v1/pod-action-evidence/*` with grant + shipment proof (closes J-408-POD-MED-001 / LOW-001).
- Object storage remains outside DB TX; compensation/orphan cleanup owned by Document Service (A6).
- Create has no document ID yet → parent/related binding required.
- jti spend must commit in the **same Postgres transaction** as the business mutation.

**B discovery migration stance (`MIGRATION_REQUIRED=NO`) is superseded** by Controller `REPLAY_PROTECTION=PERSISTENT_TRANSACTIONAL` and `DOCUMENT_CREATE_IDEMPOTENCY=PERSISTENT`.

---

## 3. Absorbed Agent C discovery (shipment resource authority)

Source: transcript `23fd2a92-808c-4ef6-98c5-aa8d77228cdd` · `FINAL_VERDICT=DISCOVERY_COMPLETE` · main `77558125`  
Audit extract: `artifacts/cp02b-contract-freeze-r1/cp02b-agent-c-discovery-extract.txt`

**Accepted server resource pins (must appear in POD `resource_binding`):**

| Pin | Source |
|-----|--------|
| `shipment_id` | `transport.shipments.id` via action row |
| `SHIPMENT_TENANT_ID` | `shipments.tenant_id` / action `shipment_tenant_id` |
| `OPERATING_TENANT_ID` / `DOCUMENT_TENANT_ID` | `transport_executions.operating_tenant_id` (must equal document tenant) |
| `SOURCE_CARRIER_COMPANY_ID` | shipment activation pin source company (`shipments.carrier_company_id` context) |
| `OPERATING_CARRIER_COMPANY_ID` | `transport_executions.carrier_company_id` (NOT NULL) |
| `execution_id`, `execution_action_id`, `execution_stop_id` | action row |
| `cargo_id` | action row |
| `driver_id`, `vehicle_id` | execution (required for POD eligibility) |
| `action.version` | fencing token for TOCTOU |
| `revision_id` + revision ACTIVE | active execution revision |
| `relationship_head_id` + `relationship_version_id` | activation-locked relationship; head must remain ACTIVE at locked version for new intent/complete |

**Accepted eligibility (no state-machine rewrite):**

- `action_type=DELIVERY`
- `action.status=PENDING` for intent
- revision ACTIVE; active shipment slot matches
- shipment `deleted_at IS NULL` and status ≠ `CANCELLED`
- execution `driver_id` and `vehicle_id` present

**Accepted invariants:**

- `ConfirmOwnership(tenant, shipment_id)` is necessary but **not sufficient**.
- `X-Internal-Service-Name` is not authority.
- Body UUID substitution vs action row = conflict.
- Existing POD idempotency unique keys reused; do not invent a second POD idempotency store.
- Legacy pod-uploads stay closed.
- Fail closed if shipment-service unavailable.

---

## 4. Absorbed Agent J target contract

Source: transcript `2c4dcddb-9bcf-470d-95b3-992934745560` · stage `COMMERCIAL-MVP-CP02B-UNIFIED-AUTHORITY-CONTRACT-REVIEW-0.1`  
Audit extract: `artifacts/cp02b-contract-freeze-r1/cp02b-agent-j-contract-review-0.1.txt`

**Accepted as normative target, with Controller overrides in §0 and §5:**

- Dual issuers: api-gateway (document MVP ops), shipment-service (POD chain).
- Document-service VERIFY_ONLY; hop `internalauth` remains required and does not replace grant.
- Claims shape (iss/aud/kid/sub/act_*/tenant/company/operation/resource_*/iat/exp/jti/request binding).
- Persistent jti spend + document.create idempotency migrations.
- PR sequence: shared package → shipment POD issuer → document verifier → E2E.
- E2E removes `seedCompletedPODFixture`; financial closeout asserts `pod_delivery_action_evidence`.
- `#360` static tokens are hop auth only — not sole authority.
- `integrationauth` patterns reusable; ERP integration JWT **must not** be a write grant.

**Crypto override:** J provisional HS256 → Controller **Ed25519**.

---

## 5. Frozen grant format (WriteAuthorityGrant.v1)

### 5.1 Transport

- Compact JWS.
- Header: `alg` = **`EdDSA` only**; `kid` required; `typ` = `write-authority+jwt` (recommended).
- Reject: missing/unknown `alg`, `alg=none`, HS*, RS*, any alg≠EdDSA, unknown `kid`, empty keyring.
- Presentation: `Authorization: Bearer <write-grant>` on document-service write routes (distinct from end-user JWT and from ERP integration JWT).
- Hop gate: existing `X-Internal-Service-Token` still required on internal routes; grant ≠ hop auth.

### 5.2 Required claims

| Claim | Rule |
|-------|------|
| `iss` | Exact allowlisted issuer identity (see §5.4) |
| `aud` | Exact `bintrans/document-service` |
| `kid` | Key id present in verify ring for that issuer |
| `sub` | User UUID or service principal UUID |
| `act_kind` | `USER` \| `SERVICE` |
| `act_service` | `api-gateway` \| `shipment-service` (required when `act_kind=SERVICE`; for USER grants set to issuing service) |
| `tenant_id` | **DOCUMENT_TENANT_ID** for the write |
| `company_id` | Granted company UUID (membership-proven for USER) |
| `operation` | Exact enum; must match route allowlist |
| `resource_type` | See §6 |
| `resource_id` | UUID or null only when create-parent binding applies |
| `resource_binding` | Canonical JSON object (sorted keys); hashed into request binding |
| `iat` | Unix seconds |
| `exp` | `iat + ttl`, `ttl ≤ 60` |
| `jti` | UUID; single-use |
| `request_binding_hash` | SHA-256 hex of canonical request binding (§5.5) |

Optional fencing fields inside `resource_binding` (required for POD): `action_version`, `execution_revision_id`, `relationship_head_id`, `relationship_version_id`, pin fingerprint.

Clock skew: verifier accepts `nbf/iat/exp` with **±5 seconds** skew only. No `nbf` in future beyond skew.

### 5.3 Key separation

| Role | Keys | May sign? | May verify? |
|------|------|-----------|-------------|
| api-gateway | Ed25519 keypair `iss=bintrans/api-gateway` | YES (own private) | own pub for self-test only |
| shipment-service | **Separate** Ed25519 keypair `iss=bintrans/shipment-service` | YES (own private) | own pub for self-test only |
| document-service | Public keys only for both issuers (`kid` map) | **NO** — VERIFY_ONLY | YES |
| Clients / browsers | none | NO | NO |

- Private signing keys **MUST NOT** be deployed to document-service.
- Keys ≠ user JWT HS256 secret ≠ `X-Internal-Service-Token` ≠ ERP integration JWT secret.
- Rotation: dual-`kid` verify window; issuers sign with current `kid` only.
- Empty/misconfigured key material → fail-closed (same spirit as PR #408).

### 5.4 Issuer operation allowlists

**`iss=bintrans/api-gateway` ONLY:**

- `document.create`
- `document.file.upload`
- `document.attachment.create`
- `document.attachment.finalize`
- `document.ready_for_signing`
- `document.cancel`
- `document.archive`

**`iss=bintrans/shipment-service` ONLY:**

- `pod.action.intent`
- `pod.action.content`
- `pod.action.complete`

Any operation outside the issuer allowlist → signature-valid grant still **DENY**.

### 5.5 Request binding (not path-template-only)

Canonical preimage (UTF-8, `\n`-joined, SHA-256 hex → `request_binding_hash`):

1. HTTP method (uppercase)
2. Concrete request path **with actual resource IDs** (not `{id}` templates)
3. `idempotency_key` (required for `document.create` and POD intent/complete; empty token `""` only when operation contractually has no key)
4. Canonical JSON of authority-relevant body fields (sorted keys, no insignificant whitespace)
5. For file bytes path: `content_sha256`, `byte_size`, `upload_intent_id`, `mime_type`

**Multipart rule:** do **not** hash raw multipart frames (ambiguous boundary/canonicalization).  
Upload flow:

1. `pod.action.intent` / `document.file.upload` grant binds declared `max_bytes`, `mime_type`, and parent pins.
2. Client uploads bytes; service computes `content_sha256` + `byte_size`.
3. `pod.action.content` / finalize path binds those exact checksum/size/upload identity values.
4. Mismatch → DENY, zero business completion.

---

## 6. Resource binding

### 6.1 Tenant / company vocabulary (must not collapse)

| Name | Meaning |
|------|---------|
| `SHIPMENT_TENANT_ID` | `transport.shipments.tenant_id` |
| `OPERATING_TENANT_ID` | `transport_executions.operating_tenant_id` |
| `DOCUMENT_TENANT_ID` | Tenant of the document write; for POD **equals** `OPERATING_TENANT_ID` |
| `SOURCE_CARRIER_COMPANY_ID` | Source/activation carrier company context |
| `OPERATING_CARRIER_COMPANY_ID` | Execution operating carrier (`NOT NULL`) |

Grant `tenant_id` = `DOCUMENT_TENANT_ID`. Cross-tenant POD must still carry both shipment and operating tenant pins in `resource_binding`.

### 6.2 `document.create` (A2)

- `resource_type=parent_resource`
- `resource_id=null`
- `resource_binding.related_entity_type=SHIPMENT` (**only** initial scope)
- `resource_binding.related_entity_id=<shipment_uuid>`
- `resource_binding.owner_company_id` must equal grant `company_id`
- Gateway proves: end-user JWT → ACTIVE membership for `company_id` → shipment party authorization for that company on the shipment (server read) → RBAC permission for create
- `PLATFORM_ADMIN` cross-company: **DEFAULT_DENY** (A4)
- Client-supplied document ID is ignored/forbidden as authority
- Requires header `Idempotency-Key` bound into `request_binding_hash`

### 6.3 Existing document mutations

- `resource_type=document` (or `attachment` when attachment-scoped)
- `resource_id` = URL document/attachment UUID
- URL/body IDs must equal grant; stored document tenant/owner_company must equal grant; mismatch → DENY with existence-indistinguishable response where applicable

### 6.4 POD (Agent C pins)

- `resource_type=execution_action`
- `resource_id=execution_action_id`
- `resource_binding` MUST include Agent C pins listed in §3
- Body UUIDs that disagree with server pins → conflict / DENY
- Content/complete additionally bind `upload_intent_id`, upload-token hash match, `content_sha256`, `byte_size`

---

## 7. Identity and company authority (issuance)

| Concern | Contract |
|---------|----------|
| JWT verification source | api-gateway existing Auth middleware (user JWT). Grant trust root is **Ed25519 write-authority keys**, not user JWT alone |
| Trusted subject | Gateway-verified `sub` after strip of untrusted identity headers |
| Tenant source | Server-side document/shipment facts — not client `X-Tenant-ID` |
| Company membership | identity `ListUserCompanies` status=ACTIVE (or equivalent existing gateway enforcer) |
| RBAC | Existing permission names (align with `document.*`); no second policy engine |
| Company scope | grant `company_id` must match membership + resource party set |
| Resource ownership | Document row / shipment proof — never headers |
| Revocation | See §9 |
| Fail-closed | Identity/membership/shipment proof/keyring unavailable → DENY, zero writes |
| J-W1.3-M001 | Orthogonal; do not import attestation-only TrustedServerOrigin |

---

## 8. Migration design (DESIGN_GO=YES · IMPLEMENTATION_GO=NO)

**Do not create SQL files in this stage. Do not apply migrations. Do not move head off 000105.**

### 8.1 Proposed numbers (collision-checked)

| Proposed | Purpose |
|----------|---------|
| **000106** | `documents.write_grant_spent` |
| **000107** | `documents.document_create_idempotency` |

**Collision check (R1):**

- `origin/main` head = `000105_platform_postgres_role_foundation_v0_2_i1`
- Sampled open PRs (#350/#360/#368/#370/#384/#397/#401/#403/#418): **no** `000106+` migration files
- Local untracked `000019_*` is unrelated projection work and **must not** be used as CP-02B numbers
- **MIGRATION_COLLISION_CHECK=CLEAR_FOR_000106_000107** (re-check at implementation GO)

### 8.2 Table: `documents.write_grant_spent`

```text
jti              uuid PRIMARY KEY
iss              text NOT NULL
aud              text NOT NULL
operation        text NOT NULL
tenant_id        uuid NOT NULL
company_id       uuid NOT NULL
subject_id       uuid NOT NULL
request_binding_hash char(64) NOT NULL
resource_type    text NOT NULL
resource_id      uuid NULL
spent_at         timestamptz NOT NULL DEFAULT now()
expires_at       timestamptz NOT NULL
```

- **Uniqueness:** PRIMARY KEY(`jti`) — global single spend
- **Tenant isolation:** `tenant_id` column mandatory; RLS policy `tenant_id = current_setting(...)` when platform RLS pattern applies; least-privilege GRANT to `document_runtime` only INSERT/SELECT
- **Replay behavior:** INSERT in same TX as business mutation; conflict on `jti` → if stored `request_binding_hash` matches and prior mutation succeeded, return **idempotent prior result**; if hash differs → **409 conflict**, no mutation
- **Concurrent TX:** rely on PK conflict; loser does not mutate
- **Rollback:** TX abort removes spend row → grant may retry until `exp`
- **Retention:** retain until `expires_at + 24h` (audit margin); cleanup job owned by Agent B (A6)
- **UP:** create table + indexes `(tenant_id, spent_at)`, `(expires_at)`
- **DOWN:** drop table (safe only if no production spend rows / feature flag off)

### 8.3 Table: `documents.document_create_idempotency`

```text
tenant_id        uuid NOT NULL
company_id       uuid NOT NULL
idempotency_key  varchar(128) NOT NULL
request_fingerprint char(64) NOT NULL  -- equals request_binding_hash
document_id      uuid NOT NULL
jti              uuid NOT NULL
created_at       timestamptz NOT NULL DEFAULT now()
PRIMARY KEY (tenant_id, company_id, idempotency_key)
UNIQUE (document_id)
```

- Same Idempotency-Key + same fingerprint → return existing `document_id`
- Same key + **different** fingerprint → **409 conflict**
- Insert in same TX as `CreateDocument`
- Retention: 7–30 days (implementation config); cleanup Agent B
- RLS + least privilege as above

### 8.4 E2E stand pinned to 000105

- Contract stage does **not** change E2E migration head.
- Implementation PRs that introduce 000106/000107 require separate Controller `MIGRATION_IMPLEMENTATION_GO`.
- Until then, E2E stand remains compatible with **000105**; positive grant HTTP path cannot claim durable jti spend in CI until migrations land.
- `E2E_000105_IMPACT=DOCUMENTED_NO_HEAD_MOVE`

---

## 9. Revocation and TOCTOU

### 9.1 When authorization becomes effective

Authorization for a write is **effective only at successful commit** of:

1. cryptographic grant verify + allowlist checks  
2. request-binding match  
3. insert into `write_grant_spent` (and create-idempotency row when applicable)  
4. business mutation  

in **one document-service Postgres transaction**.

Issuance of a grant is **not** final authority for a later different operation.

### 9.2 Point-in-time vs complete-after-revoke

| Step | Rule |
|------|------|
| Intent | Shipment-service re-reads pins; mints `pod.action.intent` grant; document spends jti + inserts intent |
| Content | New grant `pod.action.content`; binds upload identity + checksum; may complete byte PUT if intent still `pending|uploaded` and pins match stored intent |
| Complete | **Requires a new** `pod.action.complete` grant minted **after** fresh shipment proof that action still PENDING, relationship still ACTIVE at locked version, driver/vehicle still present, revision ACTIVE |
| After membership/carrier/driver/relationship revoke | New intent/complete grants **must not** issue; if somehow presented, document verifier still checks stored pins + (for complete) rejects when shipment proof/fencing mismatch is detected at mint time |
| Completed evidence | Immutable; revoke does not delete completed POD |

**Contradiction resolution:** a grant is operation-scoped and single-use. Intent grant **never** authorizes complete. Therefore revoke-after-intent blocks complete by refusing a new complete grant / failing fencing checks — without claiming the intent grant is “live authority” forever.

### 9.3 Cross-service atomicity (honest guarantee)

Strict atomic revoke across shipment DB and document DB is **not achievable** in CP-02B.

**Guaranteed:**

- Single-DB atomicity for grant spend + document/POD mutation.
- Fencing tokens in `resource_binding` (`action_version`, relationship version, revision id).
- Complete path requires freshly minted grant after re-proof.

**Residual risk window:**

- Time between shipment-service proof read and document TX commit for that operation (bounded by grant TTL ≤ 60s, typically much less).
- A revoke that lands inside that window could theoretically allow one in-flight intent/content if mint already occurred; complete still needs a new mint after re-proof.
- **Do not claim instantaneous cross-service revocation.**

**Fencing contract:** if `action.version` (or locked relationship version / revision) differs from grant binding at complete mint or verify → DENY.

---

## 10. POD state machine compatibility

| Topic | Contract |
|-------|----------|
| Path | Existing `/internal/v1/pod-action-evidence` intent → content → complete |
| Legacy | `/internal/v1/pod-uploads` remains denyWrite |
| Mandatory POD | When `pod_required=true`, shipment-service refuses **financial/delivery closeout that depends on POD evidence** until `documents.pod_delivery_action_evidence` exists |
| No cyclic dependency | Delivery execution may progress operationally; **financial closeout predicate** (A7) requires evidence row — delivery recording must not require POD to exist before intent can be created |
| Action PENDING | Required for new intent; non-PENDING → deny intent/complete |
| Idempotent read of completed op | Replay with same jti+binding or same POD idempotency key returns stored result without second mutation |
| Repeat write | New jti required; spent jti with different binding → 409; business duplicate create blocked by idempotency table |
| Financial closeout | Assert `pod_delivery_action_evidence` only; legacy upload intent **not** accepted (`A7_LEGACY_BYPASS_ALLOWED=NO`) |

---

## 11. Cross-service interfaces

### Agent A — Gateway / Identity / Company / shared package

- Authenticate user JWT; strip untrusted identity/internal headers.
- Verify ACTIVE membership + RBAC + shipment party for document ops.
- Mint Ed25519 grants for §5.4 gateway allowlist only.
- Own `packages/shared-go/writeauthority` API (claims, sign, verify, canonical RBH).
- Own E2E transport-flow grant path after B+C land.

### Agent C — Shipment Service

- Internal resource proof reader returning §3 pins (not ConfirmOwnership alone).
- Mint Ed25519 POD grants only; embed pins + fencing versions.
- Delivery/POD compatibility guards for mandatory POD closeout.
- No document router ownership; no document private keys.

### Agent B — Document Service

- VERIFY_ONLY: verify Ed25519 grants for both issuers; enforce allowlists.
- Replace deny middleware with verifier allow-path for authorized ops only.
- Persist jti spend + create idempotency; transactional with mutations.
- POD evidence verify against grant pins; object storage compensation / orphan cleanup (A6).
- Signing recovery stays denied.

### Agent J

- Targeted contract review of this R1 artifact.
- Security review of subsequent implementation PRs.

**Forbidden:** arbitrary headers as authorization proof; document-service grant issuance; ERP integration JWT as write grant; accepting arbitrary `alg`/`kid`.

---

## 12. Implementation ownership matrix

| AGENT | SERVICE | FILE_SCOPE | INTERFACE_OWNER | DEPENDENCIES | IMPLEMENTATION_TASK | ACCEPTANCE_TESTS |
|-------|---------|------------|-----------------|--------------|---------------------|------------------|
| A | shared-go | `packages/shared-go/writeauthority/**` | A | none | Claims/sign/verify/RBH; Ed25519 helpers | Unit crypto, alg/kid reject, allowlist helpers |
| A | api-gateway | `services/api-gateway/internal/**` (auth, companycontext, document client/handlers for grant mint) | A | writeauthority; identity membership | Issue document-op grants | Issuer allowlist, membership deny, header strip |
| A | e2e | `tests/bintrans-e2e-transport-flow/**` | A | B verifier + C POD issuer | HTTP grant path; remove SQL POD fixture | GRANT-018; financial closeout on evidence |
| B | document-service | `services/document-service/internal/http/**`, `.../service/**`, `cmd/server/main.go` | B | writeauthority (import only) | Verifier middleware; spend/idempotency; POD verify; cleanup | GRANT-001…020 minus E2E ownership |
| B | migrations (later) | `infrastructure/migrations/000106*`, `000107*` | B | Controller IMPLEMENTATION_GO | Create tables + RLS/grants | Migration up/down tests |
| C | shipment-service | proof reader + POD grant mint + delivery/POD guards; repos around execution/action | C | writeauthority | Resource proof + POD issuer | Pin match/mismatch; revoke; version fence |
| J | n/a | review only | J | R1 artifact + PRs | Contract + PR security review | Review verdicts |

### Shared file conflicts (parallel edit forbidden)

| File | Sole editor |
|------|-------------|
| `packages/shared-go/writeauthority/**` | A |
| `services/api-gateway/internal/http/router.go` (+ document/POD gateway clients) | A |
| `services/document-service/internal/http/router.go` | B |
| `services/document-service/internal/http/handlers/document_write_authority.go` | B |
| `services/document-service/internal/http/handlers/pod_action_evidence_handler.go` | B |
| shipment proof/issuer new files + shipment router hooks | C |
| `tests/bintrans-e2e-transport-flow/transport_flow_test.go` | A (after B+C) |
| `packages/shared-go/internalauth/**` | read-only unless Controller GO |
| `packages/shared-go/integrationauth/**` | read-only (pattern only) |

### PR sequence

1. **PR-A1** — `writeauthority` + gateway document grant issuance (document routes still deny on B side until PR-B)
2. **PR-C1** — shipment proof API + POD grant issuance (depends A1)
3. **PR-B1** — document verifier + transactional spend/idempotency (**migrations only with IMPLEMENTATION_GO**) + open 7 doc ops + POD verify (depends A1; POD E2E needs C1)
4. **PR-A2** — E2E transport-flow HTTP POD + financial closeout without SQL fixture (depends B1+C1)
5. Agent J reviews each PR; merge order **A1 → C1 → B1 → A2**

`PARALLEL_AFTER_A1`: B and C may proceed on disjoint FILE_SCOPE.

---

## 13. Security test matrix (mandatory)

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
| GRANT-012 | Replay spent jti → idempotent same binding OR deny/conflict; no second business effect |
| GRANT-013 | Revoked membership → no new grant; presented old complete path denied |
| GRANT-014 | Identity/membership unavailable → fail-closed |
| GRANT-015 | Shipment authority unavailable → fail-closed |
| GRANT-016 | Direct document-service bypass without grant → deny |
| GRANT-017 | Signing recovery remains denied |
| GRANT-018 | Authorized POD HTTP E2E intent/content/complete; financial closeout via `pod_delivery_action_evidence` |
| GRANT-019 | Denied operation has zero business effects (DB + finance + CT) |
| GRANT-020 | Authz/resource change before write (version/relationship/driver) → deny |

Additional: Idempotency-Key fingerprint conflict → 409; unknown alg/kid → deny; gateway cannot mint POD ops; shipment cannot mint document ops; document cannot sign.

---

## 14. Residual risks (accepted for R1)

1. Cross-service revoke residual window ≤ grant TTL (documented §9.3).
2. Object storage orphan after failed post-PUT DB commit — mitigated by A6 cleanup, not XA.
3. J-408-NET-001 network exposure of document port → CP-03 ops proof.
4. Issue #343 remains partially open until positive authority + network proof.
5. Migration implementation not authorized until Controller GO — durable replay absent on 000105-only stands.
6. `PLATFORM_ADMIN` cross-company remains DEFAULT_DENY until explicit future Controller policy change.

---

## 15. Open architecture decisions after R1

**None that block J targeted freeze review.**

Deferred (explicitly out of R1 implementation scope):

- Expanding create parents beyond SHIPMENT
- Migrating pod-action hop token into grant-only auth (token remains hop; grant is resource authority)
- JWKS distribution (static per-env pubkey map for v1)
- Instantaneous cross-DB revocation bus

---

## 16. Freeze statement

Agent A freezes WriteAuthorityGrant.v1 as above for Agents A/B/C implementation **after** Agent J targeted contract review and a **separate** Controller implementation GO.

No product code, migration files, merges, staging/production changes, or real signing provider enablement are authorized by this document alone.
