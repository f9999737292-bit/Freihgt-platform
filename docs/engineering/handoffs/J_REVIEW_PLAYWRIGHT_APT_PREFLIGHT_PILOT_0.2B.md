# Independent J review package — Playwright APT preflight pilot 0.2B

## Scope
- Composite: `.github/actions/playwright-ubuntu-apt-preflight/`
- Pilot workflow change: `rfx-buyer-xlsx-browser-e2e` only in `.github/workflows/ci.yml`
- Branch: `fix/ci-playwright-apt-reliability-pilot-v0.2b`

## Review focus
1. Preflight fail-closed behavior (no playwright install on failure).
2. No persistent APT mutation; trusted sources only.
3. Pilot isolation (single job).
4. Residual risk: Playwright second APT refresh after preflight (`LIMITATIONS.md`).
5. PWAPT-001..012 simulation evidence in implementation report.

## Out of scope for this pilot
- Other browser jobs, runner OS pin, container migration, Procurement job integration.