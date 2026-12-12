# Playwright Ubuntu APT preflight — limitations

## Runtime proof

- Git Bash **synthetic** simulations (PWAPT-001..042) are **not** Linux GitHub Actions runner proof.
- Production runners invoke `apt-get update` via passwordless `sudo -n` when the step user is non-root.
- Non-root runners without passwordless sudo fail closed before APT mutation (no unprivileged `apt-get update` fallback).
- Permanent APT privilege/index failures skip further readiness retries; transient failures keep bounded retries.
- `timeout --kill-after` applies to the privileged `apt-get update` child tree (GNU timeout semantics on Linux runners).
- **Hosted exact-head pilot CI** on `ubuntu-latest` is required before broad rollout.

## Playwright install coupling

- A successful preflight does **not** guarantee `pnpm exec playwright install --with-deps chromium` succeeds.
- Playwright may perform a **second** `apt-get` refresh after preflight.
- APT instability is **not proven eliminated** by preflight or by three successful hosted runs.

## Package checks

- Seven font packages are validated as **installation candidates** after a successful `apt-get update` in the same attempt.
- This does **not** represent every Playwright system dependency.

## Mirror policy

- Only **active** traditional and deb822 records pointing at supported official Ubuntu archive hostnames are accepted.
- Supported hostnames include `archive.ubuntu.com`, regional `*.archive.ubuntu.com`, `security.ubuntu.com`, `azure.archive.ubuntu.com`, `ports.ubuntu.com`.
- Arbitrary hosts or substring spoofing (e.g. `archive.ubuntu.com.invalid.example`) are rejected.
- Mirrors outside this inventory fail closed with a diagnostic.

## Index freshness

- Readiness requires a successful `apt-get update` in the **same attempt** before package candidate checks.
- Stale cached candidates without a successful current refresh are **not** accepted.
- This does **not** cryptographically prove Release/InRelease freshness or disable `Valid-Until` semantics; full freshness proof is **out of scope**.

## Deadlines and subprocesses

- Production defaults: **3** attempts, **90s** per-attempt timeout (capped by remaining budget), **240s** total budget, backoff **5s/12s** (capped by remaining budget).
- Deadline starts at preflight `main()` entry.
- **Monotonic source:** `/proc/uptime` on Linux GitHub runners; `PWAPT_CLOCK_FILE` in simulations. Budget does **not** use wall `date +%s` when monotonic sources are available.
- If neither monotonic source exists, a logged `date +%s` fallback is used (skew-vulnerable; not expected on `ubuntu-latest`).
- `timeout --preserve-status` exit **124** is treated as failure; kill scheduling may add small tolerance beyond the nominal cap.
- Acceptance classes: **SOURCE_ACCEPTANCE** (structured parsing), **SYNTHETIC_TEST_ACCEPTANCE** (mocked PWAPT), **REAL_LINUX_RUNTIME_ACCEPTANCE** (hosted CI only).

## Reliability debt

- `APT_RELIABILITY_DEBT` remains **OPEN** until sustained hosted evidence and optional rollout stages complete.
- Three naturally occurring successful hosted executions are desired before broad rollout; do not manufacture runs via no-op commits or manual reruns.