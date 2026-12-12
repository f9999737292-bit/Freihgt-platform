#!/usr/bin/env bash
# Synthetic PWAPT-001..042 (mocked apt, fixtures, monotonic PWAPT_CLOCK_FILE).
set -euo pipefail

ACTION_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PREFLIGHT="${ACTION_DIR}/preflight.sh"
MOCK_BIN="${ACTION_DIR}/tests/mock-bin"
FIXTURES="${ACTION_DIR}/tests/fixtures"

rm -rf "${MOCK_BIN}" "${FIXTURES}"

export PWAPT_MAX_ATTEMPTS=3
export PWAPT_PER_ATTEMPT_TIMEOUT_SEC=30
export PWAPT_TOTAL_BUDGET_SEC=120
export PWAPT_CMD_DIR="${MOCK_BIN}"
export PWAPT_TIMEOUT_KILL_AFTER_SEC=0
export PWAPT_SIMULATE_NON_ROOT=1

pass=0
fail=0
not_run=0

run_case() {
  local id=$1
  local expect_rc=$2
  local scenario=$3
  local fixture=$4
  export PWAPT_TEST_ROOT="${FIXTURES}/${fixture}"
  export PWAPT_SCENARIO="${scenario}"
  export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-${id}"
  export PWAPT_CMD_DIR="${MOCK_BIN}"
  export PATH="${MOCK_BIN}:/usr/bin:/bin:/mingw64/bin"
  rm -rf "${PWAPT_STATE_DIR}"
  mkdir -p "${PWAPT_STATE_DIR}"
  if [[ -n "${5:-}" ]]; then
    export PWAPT_CLOCK_FILE="${PWAPT_STATE_DIR}/clock"
    echo "${5}" >"${PWAPT_CLOCK_FILE}"
  else
    unset PWAPT_CLOCK_FILE
    unset PWAPT_CLOCK_NOW
  fi
  set +e
  bash "$PREFLIGHT" >/tmp/pwapt-"${id}".out 2>/tmp/pwapt-"${id}".err
  local rc=$?
  set -e
  if [[ "$rc" -ne "$expect_rc" ]]; then
    echo "PWAPT-${id}: FAIL expected_exit=${expect_rc} actual_exit=${rc}"
    tail -n 25 /tmp/pwapt-"${id}".err || true
    fail=$((fail + 1))
    return 1
  fi
  echo "PWAPT-${id}: PASS exit=${rc}"
  pass=$((pass + 1))
}

mkdir -p "${MOCK_BIN}"
setup_fixtures() {
  mkdir -p "${FIXTURES}/healthy/etc/apt/sources.list.d"
  cat >"${FIXTURES}/healthy/etc/os-release" <<'EOF'
ID=ubuntu
VERSION_ID=26.04
EOF
  cat >"${FIXTURES}/healthy/etc/apt/sources.list" <<'EOF'
deb http://archive.ubuntu.com/ubuntu/ resolute main universe
EOF

  mkdir -p "${FIXTURES}/alternate-mirror/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/alternate-mirror/etc/os-release"
  cat >"${FIXTURES}/alternate-mirror/etc/apt/sources.list" <<'EOF'
deb http://fr.archive.ubuntu.com/ubuntu/ resolute main universe
EOF

  mkdir -p "${FIXTURES}/invalid-os/etc/apt"
  cat >"${FIXTURES}/invalid-os/etc/os-release" <<'EOF'
ID=debian
VERSION_ID=12
EOF

  mkdir -p "${FIXTURES}/commented-only/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/commented-only/etc/os-release"
  cat >"${FIXTURES}/commented-only/etc/apt/sources.list" <<'EOF'
# deb http://archive.ubuntu.com/ubuntu/ resolute main universe
EOF

  mkdir -p "${FIXTURES}/deb822-disabled/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/deb822-disabled/etc/os-release"
  : >"${FIXTURES}/deb822-disabled/etc/apt/sources.list"
  cat >"${FIXTURES}/deb822-disabled/etc/apt/sources.list.d/ubuntu.sources" <<'EOF'
Types: deb
URIs: http://archive.ubuntu.com/ubuntu
Suites: resolute
Components: main universe
Enabled: no
EOF

  mkdir -p "${FIXTURES}/deb822-mixed/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/deb822-mixed/etc/os-release"
  : >"${FIXTURES}/deb822-mixed/etc/apt/sources.list"
  cat >"${FIXTURES}/deb822-mixed/etc/apt/sources.list.d/ubuntu.sources" <<'EOF'
Types: deb
URIs: http://archive.ubuntu.com/ubuntu
Suites: resolute
Components: main
Enabled: no

Types: deb
URIs: http://azure.archive.ubuntu.com/ubuntu
Suites: resolute
Components: main universe
EOF

  mkdir -p "${FIXTURES}/spoof-host/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/spoof-host/etc/os-release"
  cat >"${FIXTURES}/spoof-host/etc/apt/sources.list" <<'EOF'
deb http://archive.ubuntu.com.invalid.example/ubuntu/ resolute main
EOF

  mkdir -p "${FIXTURES}/no-ubuntu-source/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/no-ubuntu-source/etc/os-release"
  cat >"${FIXTURES}/no-ubuntu-source/etc/apt/sources.list" <<'EOF'
deb [arch=amd64] https://packages.microsoft.com/ubuntu/26.04/prod resolute main
EOF

  # GitHub Actions ubuntu-26.04: deb822 stanzas use mirror+file per runner-images configure-apt-sources.sh.
  mkdir -p "${FIXTURES}/runner-github-ubuntu26/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/runner-github-ubuntu26/etc/os-release"
  : >"${FIXTURES}/runner-github-ubuntu26/etc/apt/sources.list"
  cat >"${FIXTURES}/runner-github-ubuntu26/etc/apt/apt-mirrors.txt" <<'EOF'
http://azure.archive.ubuntu.com/ubuntu/	priority:1
https://archive.ubuntu.com/ubuntu/	priority:2
https://security.ubuntu.com/ubuntu/	priority:3
EOF
  cat >"${FIXTURES}/runner-github-ubuntu26/etc/apt/sources.list.d/ubuntu.sources" <<'EOF'
Types: deb
URIs: mirror+file:/etc/apt/apt-mirrors.txt
Suites: resolute resolute-updates resolute-backports
Components: main universe restricted multiverse
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg

Types: deb
URIs: mirror+file:/etc/apt/apt-mirrors.txt
Suites: resolute-security
Components: main universe restricted multiverse
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg
EOF

  mkdir -p "${FIXTURES}/runner-github-mirror-spoof/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/runner-github-mirror-spoof/etc/os-release"
  : >"${FIXTURES}/runner-github-mirror-spoof/etc/apt/sources.list"
  cat >"${FIXTURES}/runner-github-mirror-spoof/etc/apt/apt-mirrors.txt" <<'EOF'
https://packages.microsoft.com/ubuntu/26.04/prod	priority:1
EOF
  cat >"${FIXTURES}/runner-github-mirror-spoof/etc/apt/sources.list.d/ubuntu.sources" <<'EOF'
Types: deb
URIs: mirror+file:/etc/apt/apt-mirrors.txt
Suites: resolute
Components: main
EOF

  mkdir -p "${FIXTURES}/runner-github-empty-mirrors/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/runner-github-empty-mirrors/etc/os-release"
  : >"${FIXTURES}/runner-github-empty-mirrors/etc/apt/sources.list"
  : >"${FIXTURES}/runner-github-empty-mirrors/etc/apt/apt-mirrors.txt"
  cat >"${FIXTURES}/runner-github-empty-mirrors/etc/apt/sources.list.d/ubuntu.sources" <<'EOF'
Types: deb
URIs: mirror+file:/etc/apt/apt-mirrors.txt
Suites: resolute
Components: main
EOF

  mkdir -p "${FIXTURES}/runner-github-aws-mirror/etc/apt/sources.list.d"
  cp "${FIXTURES}/healthy/etc/os-release" "${FIXTURES}/runner-github-aws-mirror/etc/os-release"
  : >"${FIXTURES}/runner-github-aws-mirror/etc/apt/sources.list"
  cat >"${FIXTURES}/runner-github-aws-mirror/etc/apt/apt-mirrors.txt" <<'EOF'
http://us-east-2.ec2.archive.ubuntu.com/ubuntu/	priority:1
https://archive.ubuntu.com/ubuntu/	priority:2
https://security.ubuntu.com/ubuntu/	priority:3
EOF
  cp "${FIXTURES}/runner-github-ubuntu26/etc/apt/sources.list.d/ubuntu.sources" \
    "${FIXTURES}/runner-github-aws-mirror/etc/apt/sources.list.d/ubuntu.sources"
}
setup_fixtures

cat >"${MOCK_BIN}/sleep" <<'MOCK'
#!/usr/bin/env bash
sec=${1:-0}
if [[ -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" ]]; then
  cur="$(cat "${PWAPT_CLOCK_FILE}")"
  echo $((cur + sec)) >"${PWAPT_CLOCK_FILE}"
fi
MOCK

cat >"${MOCK_BIN}/timeout" <<'MOCK'
#!/usr/bin/env bash
duration=""
preserve=0
args=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --preserve-status) preserve=1; shift ;;
    --kill-after) shift; [[ $# -gt 0 ]] && shift ;;
    [0-9]*) duration="$1"; shift ;;
    *) break ;;
  esac
done
cmd=("$@")
if [[ -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" && -n "$duration" ]]; then
  cur="$(cat "${PWAPT_CLOCK_FILE}")"
  echo $((cur + duration)) >"${PWAPT_CLOCK_FILE}"
fi
case "${PWAPT_SCENARIO:-}" in
  timeout_kill_grace)
    echo "PWAPT: simulated timeout kill grace" >&2
    exit 124
    ;;
esac
"${cmd[@]}"
MOCK

cat >"${MOCK_BIN}/apt-get" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
state_dir="${PWAPT_STATE_DIR:-/tmp/pwapt-state-default}"
mkdir -p "$state_dir"
count=0
if [[ -f "${state_dir}/apt_get_count" ]]; then
  count="$(cat "${state_dir}/apt_get_count")"
fi
if ! [[ "$*" == *" -s"* ]]; then
  count=$((count + 1))
  echo "$count" > "${state_dir}/apt_get_count"
fi
if [[ -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" ]]; then
  case "${PWAPT_SCENARIO:-}" in
    slow_update_85|timing_prod_slow)
      cur="$(cat "${PWAPT_CLOCK_FILE}")"
      echo $((cur + 85)) >"${PWAPT_CLOCK_FILE}"
      ;;
  esac
fi
case "${PWAPT_SCENARIO:-}" in
  apt_update_fail|stale_cache_candidates)
    echo "E: Failed to fetch http://archive.ubuntu.com/ubuntu/dists/resolute/InRelease" >&2
    exit 100
    ;;
  apt_update_err_lines)
    echo "Err:1 http://archive.ubuntu.com/ubuntu resolute InRelease" >&2
    echo "E: Some index files failed to download" >&2
    exit 0
    ;;
  transient_then_ok)
    if [[ "$count" -lt 2 ]]; then
      echo "E: Failed to fetch" >&2
      exit 100
    fi
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  microsoft_only_index)
    echo "Get:1 https://packages.microsoft.com/ubuntu/26.04/prod resolute InRelease"
    exit 0
    ;;
  error_mode_unsupported)
    if [[ "${1:-}" == "-s" ]]; then
      echo "E: Option APT::Update::Error-Mode: unknown option" >&2
      exit 100
    fi
    echo "Err:1 http://archive.ubuntu.com/ubuntu resolute InRelease" >&2
    echo "E: Some index files failed to download" >&2
    exit 0
    ;;
  package_check_budget)
    if [[ -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" ]]; then
      cur="$(cat "${PWAPT_CLOCK_FILE}")"
      echo $((cur + 10)) >"${PWAPT_CLOCK_FILE}"
    fi
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  timing_prod_slow|slow_update_85)
    echo "E: Failed to fetch (timing_prod_slow)" >&2
    exit 100
    ;;
  success_after_deadline)
    if [[ "${1:-}" == "update" && -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" ]]; then
      cur="$(cat "${PWAPT_CLOCK_FILE}")"
      echo $((cur + ${PWAPT_TOTAL_BUDGET_SEC:-240} + 5)) >"${PWAPT_CLOCK_FILE}"
    fi
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  apt_permission_denied)
    if [[ -z "${PWAPT_SUDO_INVOKED:-}" && "$*" == *update* ]]; then
      echo "E: Could not open lock file /var/lib/apt/lists/lock - open (13: Permission denied)" >&2
      echo "E: Unable to lock directory /var/lib/apt/lists/" >&2
      exit 100
    fi
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  apt_permanent_permission)
    if [[ "$*" == *update* ]]; then
      echo "E: Could not open lock file /var/lib/apt/lists/lock - open (13: Permission denied)" >&2
      exit 100
    fi
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  healthy|missing_candidates)
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  *)
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
esac
MOCK

cat >"${MOCK_BIN}/apt-cache" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
if [[ -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" && "${PWAPT_SCENARIO:-}" == "package_check_budget" ]]; then
  cur="$(cat "${PWAPT_CLOCK_FILE}")"
  echo $((cur + 2)) >"${PWAPT_CLOCK_FILE}"
fi
state_dir="${PWAPT_STATE_DIR:-/tmp/pwapt-state-default}"
count=0
if [[ -f "${state_dir}/apt_get_count" ]]; then
  count="$(cat "${state_dir}/apt_get_count")"
fi
case "${PWAPT_SCENARIO:-}" in
  missing_candidates|microsoft_only_index|apt_update_err_lines)
    echo "Candidate: (none)"
    exit 0
    ;;
  malformed_policy)
    echo "broken-output-no-candidate-line"
    exit 0
    ;;
  transient_then_ok)
    if [[ "$count" -lt 2 ]]; then
      echo "Candidate: (none)"
      exit 0
    fi
    echo "Candidate: 1:16.0.04-1build1"
    exit 0
    ;;
  *)
    echo "Candidate: 1:16.0.04-1build1"
    exit 0
    ;;
esac
MOCK

cat >"${MOCK_BIN}/apt-config" <<'MOCK'
#!/usr/bin/env bash
if [[ "${PWAPT_SCENARIO:-}" == "error_mode_unsupported" ]]; then
  echo 'APT::Update "";'
  exit 0
fi
echo 'APT::Update::Error-Mode "any";'
MOCK

cat >"${MOCK_BIN}/sudo" <<'MOCK'
#!/usr/bin/env bash
while [[ $# -gt 0 && "$1" == "-n" ]]; do
  shift
done
if [[ "${PWAPT_SUDO_DENIED:-}" == "1" ]]; then
  exit 1
fi
if [[ "${1:-}" == "true" ]]; then
  exit 0
fi
export PWAPT_SUDO_INVOKED=1
exec "$@"
MOCK
chmod +x "${MOCK_BIN}/"*

for cmd in grep awk sed; do
  sys_path="$(PATH="/usr/bin:/bin:/mingw64/bin" command -v "$cmd" 2>/dev/null || true)"
  [[ -n "$sys_path" ]] && ln -sf "$sys_path" "${MOCK_BIN}/${cmd}"
done

run_case "001" 0 "healthy" "healthy"
run_case "002" 1 "apt_update_fail" "healthy"
run_case "003" 1 "apt_update_err_lines" "healthy"
run_case "004" 1 "microsoft_only_index" "healthy"
run_case "005" 0 "healthy" "alternate-mirror"
run_case "006" 0 "transient_then_ok" "healthy"
run_case "007" 1 "missing_candidates" "healthy"
run_case "008" 1 "healthy" "invalid-os"
run_case "009" 1 "malformed_policy" "healthy"

export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="apt_update_fail"
export PWAPT_MAX_ATTEMPTS=5
export PWAPT_TOTAL_BUDGET_SEC=1
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-010"
rm -rf "${PWAPT_STATE_DIR}"; mkdir -p "${PWAPT_STATE_DIR}"
export PWAPT_CLOCK_FILE="${PWAPT_STATE_DIR}/clock"
echo 1000 >"${PWAPT_CLOCK_FILE}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-010.out 2>/tmp/pwapt-010.err
rc=$?
set -e
[[ "$rc" -eq 1 ]] && { echo "PWAPT-010: PASS exit=${rc}"; pass=$((pass + 1)); } || { echo "PWAPT-010: FAIL rc=${rc}"; fail=$((fail + 1)); }
export PWAPT_MAX_ATTEMPTS=3
export PWAPT_TOTAL_BUDGET_SEC=120
unset PWAPT_CLOCK_NOW

mkdir -p "${MOCK_BIN}/missing"
cat >"${MOCK_BIN}/missing/apt-get" <<'MOCK'
#!/usr/bin/env bash
exit 127
MOCK
chmod +x "${MOCK_BIN}/missing/apt-get"
for cmd in grep awk sed sleep timeout; do
  sys_path="$(PATH="/usr/bin:/bin:/mingw64/bin" command -v "$cmd" 2>/dev/null || true)"
  [[ -n "$sys_path" ]] && ln -sf "$sys_path" "${MOCK_BIN}/missing/${cmd}"
done
export PWAPT_CMD_DIR="${MOCK_BIN}/missing"
export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="healthy"
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-011"
rm -rf "${PWAPT_STATE_DIR}"; mkdir -p "${PWAPT_STATE_DIR}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-011.out 2>/tmp/pwapt-011.err
rc=$?
set -e
[[ "$rc" -eq 1 ]] && { echo "PWAPT-011: PASS exit=${rc}"; pass=$((pass + 1)); } || { echo "PWAPT-011: FAIL rc=${rc}"; fail=$((fail + 1)); tail -n 15 /tmp/pwapt-011.err; }

export PWAPT_CMD_DIR="${MOCK_BIN}"
run_case "012" 1 "apt_update_err_lines" "healthy"

run_case "013" 1 "healthy" "commented-only"
run_case "014" 1 "healthy" "deb822-disabled"
run_case "015" 0 "healthy" "deb822-mixed"
run_case "016" 1 "healthy" "spoof-host"
run_case "017" 0 "healthy" "alternate-mirror"
run_case "018" 1 "stale_cache_candidates" "healthy"

export PWAPT_MAX_ATTEMPTS=3
export PWAPT_PER_ATTEMPT_TIMEOUT_SEC=90
export PWAPT_TOTAL_BUDGET_SEC=240
export PWAPT_CLOCK_NOW=2000
export PWAPT_SCENARIO="timing_prod_slow"
run_case "019" 1 "timing_prod_slow" "healthy" 2000

export PWAPT_CLOCK_NOW=3000
export PWAPT_TOTAL_BUDGET_SEC=12
export PWAPT_SCENARIO="apt_update_fail"
run_case "020" 1 "apt_update_fail" "healthy" 3000
export PWAPT_TOTAL_BUDGET_SEC=120

export PWAPT_TOTAL_BUDGET_SEC=15
export PWAPT_SCENARIO="package_check_budget"
run_case "021" 1 "package_check_budget" "healthy" 4000
export PWAPT_TOTAL_BUDGET_SEC=120

export LANG=fr_FR.UTF-8
export LC_ALL=fr_FR.UTF-8
run_case "022" 0 "healthy" "healthy"
unset LANG LC_ALL

run_case "023" 1 "error_mode_unsupported" "healthy"

export PWAPT_SCENARIO="timeout_kill_grace"
run_case "024" 1 "timeout_kill_grace" "healthy"

# Monotonic deadline vs wall-clock skew (budget uses PWAPT_CLOCK_FILE only).
cat >"${MOCK_BIN}/date" <<'MOCK'
#!/usr/bin/env bash
# Simulated backward/forward wall clock; must not affect budget when CLOCK_FILE drives monotonic ticks.
state="${PWAPT_STATE_DIR}/wall_epoch"
cur=1000
if [[ -f "$state" ]]; then cur="$(cat "$state")"; fi
case "${PWAPT_SCENARIO:-}" in
  wall_backward) cur=$((cur - 500)) ;;
  wall_forward) cur=$((cur + 9999)) ;;
esac
echo "$cur" >"$state"
echo "$cur"
MOCK
chmod +x "${MOCK_BIN}/date"
export PATH="${MOCK_BIN}:/usr/bin:/bin:/mingw64/bin"

export PWAPT_SCENARIO="wall_backward"
export PWAPT_TOTAL_BUDGET_SEC=60
run_case "025" 1 "timing_prod_slow" "healthy" 5000

export PWAPT_SCENARIO="wall_forward"
run_case "026" 1 "timing_prod_slow" "healthy" 6000
export PWAPT_TOTAL_BUDGET_SEC=120

run_case "027" 0 "healthy" "healthy"
export PWAPT_TOTAL_BUDGET_SEC=12
export PWAPT_SCENARIO="apt_update_fail"
run_case "028" 1 "apt_update_fail" "healthy" 7000
export PWAPT_TOTAL_BUDGET_SEC=120

run_case "029" 0 "transient_then_ok" "healthy"
run_case "030" 1 "timeout_kill_grace" "healthy"
export PWAPT_MAX_ATTEMPTS=3
export PWAPT_PER_ATTEMPT_TIMEOUT_SEC=90
export PWAPT_TOTAL_BUDGET_SEC=240
export PWAPT_SCENARIO="timing_prod_slow"
run_case "031" 1 "timing_prod_slow" "healthy" 8000

export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="healthy"
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-032"
rm -rf "${PWAPT_STATE_DIR}"; mkdir -p "${PWAPT_STATE_DIR}"
export PWAPT_CLOCK_FILE="${PWAPT_STATE_DIR}/clock"
echo 9000 >"${PWAPT_CLOCK_FILE}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-032.out 2>/tmp/pwapt-032.err
rc=$?
set -e
if [[ "$rc" -eq 0 ]] && LC_ALL=C grep -q 'monotonic_source=PWAPT_CLOCK_FILE' /tmp/pwapt-032.err; then
  echo "PWAPT-032: PASS exit=${rc}"
  pass=$((pass + 1))
else
  echo "PWAPT-032: FAIL rc=${rc}"
  tail -n 10 /tmp/pwapt-032.err
  fail=$((fail + 1))
fi

run_case "033" 0 "healthy" "runner-github-ubuntu26"
run_case "034" 0 "healthy" "runner-github-aws-mirror"
run_case "035" 1 "healthy" "runner-github-mirror-spoof"
run_case "036" 1 "healthy" "runner-github-empty-mirrors"

export PWAPT_TOTAL_BUDGET_SEC=15
export PWAPT_SCENARIO="success_after_deadline"
run_case "037" 1 "success_after_deadline" "healthy" 0
export PWAPT_TOTAL_BUDGET_SEC=120
export PWAPT_SCENARIO="healthy"
unset PWAPT_SIMULATE_NON_ROOT PWAPT_DISABLE_SUDO PWAPT_SUDO_INVOKED

export PWAPT_SIMULATE_NON_ROOT=1
export PWAPT_DISABLE_SUDO=1
export PWAPT_SCENARIO="apt_permission_denied"
run_case "038" 1 "apt_permission_denied" "healthy"
unset PWAPT_DISABLE_SUDO

export PWAPT_SCENARIO="apt_permission_denied"
run_case "039" 0 "apt_permission_denied" "runner-github-ubuntu26"
unset PWAPT_SIMULATE_NON_ROOT PWAPT_SCENARIO PWAPT_SUDO_INVOKED

export PWAPT_SIMULATE_NON_ROOT=1
export PWAPT_SUDO_DENIED=1
run_case "040" 1 "healthy" "healthy"
unset PWAPT_SUDO_DENIED

export PWAPT_SIMULATE_NON_ROOT=1
export PWAPT_SCENARIO="apt_permanent_permission"
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-041"
rm -rf "${PWAPT_STATE_DIR}"; mkdir -p "${PWAPT_STATE_DIR}"
run_case "041" 1 "apt_permanent_permission" "healthy"
apt_count="$(cat "${PWAPT_STATE_DIR}/apt_get_count" 2>/dev/null || echo 0)"
if [[ "$apt_count" -eq 1 ]]; then
  echo "PWAPT-041b: PASS apt_get_count=${apt_count}"
  pass=$((pass + 1))
else
  echo "PWAPT-041b: FAIL apt_get_count=${apt_count} expected 1"
  fail=$((fail + 1))
fi
unset PWAPT_SIMULATE_NON_ROOT PWAPT_SCENARIO

export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="healthy"
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-042"
rm -rf "${PWAPT_STATE_DIR}"; mkdir -p "${PWAPT_STATE_DIR}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-042.out 2>/tmp/pwapt-042.err
rc=$?
set -e
if [[ "$rc" -eq 0 ]] && grep -q 'PWAPT_DIAG: APT_PRIVILEGE_MODE=' /tmp/pwapt-042.err && grep -q 'PWAPT_DIAG: PREFLIGHT_TERMINAL_RESULT=success' /tmp/pwapt-042.err; then
  echo "PWAPT-042: PASS diagnostics present"
  pass=$((pass + 1))
else
  echo "PWAPT-042: FAIL rc=${rc}"
  tail -n 15 /tmp/pwapt-042.err
  fail=$((fail + 1))
fi

echo "PWAPT_SUMMARY pass=${pass} fail=${fail} not_run=${not_run}"
if [[ "$fail" -ne 0 ]]; then
  exit 1
fi