# Independent J final acceptance package — Playwright APT preflight 0.2D

## Candidate
- Branch: `fix/ci-playwright-apt-reliability-pilot-v0.2b`
- Base: `origin/main` @ `29619e5d` (post PR441, 77 CI jobs)
- Pilot job: `rfx-buyer-xlsx-browser-e2e` only

## 0.2D delta
- Monotonic execution budget via `/proc/uptime` (Linux) or `PWAPT_CLOCK_FILE` (tests); wall `date +%s` not used for budget when monotonic source available.
- PWAPT-001..032 synthetic suite (32/32 pass on Git Bash).
- LIMITATIONS.md acceptance classes and monotonic documentation.

## Evidence gaps
- `REAL_LINUX_RUNTIME=NOT_RUN` (no WSL/hosted CI in this task).
- `HOSTED_CI=NOT_RUN` per controller restrictions.