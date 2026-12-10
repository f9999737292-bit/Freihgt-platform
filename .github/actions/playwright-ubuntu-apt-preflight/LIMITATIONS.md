# Playwright Ubuntu APT preflight — limitations

- A successful preflight does **not** guarantee `playwright install --with-deps` succeeds: Playwright may run another `apt-get` refresh after preflight.
- Font package candidate checks cover the known failure set from CI48583865874 / CI48609578262; they do not prove every Playwright system dependency is available.
- Preflight does not install packages and does not pin runner OS images.