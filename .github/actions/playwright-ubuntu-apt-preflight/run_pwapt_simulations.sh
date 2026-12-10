#!/usr/bin/env bash
# Synthetic PWAPT-001..012 simulations using mocked apt commands and fixture roots.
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
export PATH="${MOCK_BIN}:${PATH}"

pass=0
fail=0

run_case() {
  local id=$1
  local expect_rc=$2
  local scenario=$3
  local fixture=$4
  export PWAPT_TEST_ROOT="${FIXTURES}/${fixture}"
  export PWAPT_SCENARIO="${scenario}"
  export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-${id}"
  rm -rf "${PWAPT_STATE_DIR}"
  mkdir -p "${PWAPT_STATE_DIR}"
  set +e
  bash "$PREFLIGHT" >/tmp/pwapt-"${id}".out 2>/tmp/pwapt-"${id}".err
  local rc=$?
  set -e
  if [[ "$rc" -ne "$expect_rc" ]]; then
    echo "PWAPT-${id}: FAIL expected_exit=${expect_rc} actual_exit=${rc}"
    tail -n 20 /tmp/pwapt-"${id}".err || true
    fail=$((fail + 1))
    return 1
  fi
  echo "PWAPT-${id}: PASS exit=${rc}"
  pass=$((pass + 1))
}

mkdir -p "${MOCK_BIN}"
mkdir -p "${FIXTURES}/healthy/etc/apt/sources.list.d"
mkdir -p "${FIXTURES}/alternate-mirror/etc/apt/sources.list.d"
mkdir -p "${FIXTURES}/microsoft-only/etc/apt/sources.list.d"
mkdir -p "${FIXTURES}/invalid-os/etc/apt"
mkdir -p "${FIXTURES}/no-ubuntu-source/etc/apt/sources.list.d"

# Fixtures
cat >"${FIXTURES}/healthy/etc/os-release" <<'EOF'
ID=ubuntu
VERSION_ID=26.04
EOF
cat >"${FIXTURES}/healthy/etc/apt/sources.list" <<'EOF'
deb http://archive.ubuntu.com/ubuntu/ resolute main universe
EOF

cp -r "${FIXTURES}/healthy/." "${FIXTURES}/alternate-mirror/"
cat >"${FIXTURES}/alternate-mirror/etc/apt/sources.list" <<'EOF'
deb http://fr.archive.ubuntu.com/ubuntu/ resolute main universe
EOF

cp -r "${FIXTURES}/healthy/." "${FIXTURES}/microsoft-only/"
cat >"${FIXTURES}/microsoft-only/etc/apt/sources.list" <<'EOF'
deb [arch=amd64] https://packages.microsoft.com/ubuntu/26.04/prod resolute main
EOF

cat >"${FIXTURES}/invalid-os/etc/os-release" <<'EOF'
ID=debian
VERSION_ID=12
EOF
cat >"${FIXTURES}/no-ubuntu-source/etc/os-release" <<'EOF'
ID=ubuntu
VERSION_ID=26.04
EOF
cat >"${FIXTURES}/no-ubuntu-source/etc/apt/sources.list" <<'EOF'
deb [arch=amd64] https://packages.microsoft.com/ubuntu/26.04/prod resolute main
EOF

cat >"${MOCK_BIN}/apt-get" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
state_dir="${PWAPT_STATE_DIR:-/tmp/pwapt-state-default}"
mkdir -p "$state_dir"
count=0
if [[ -f "${state_dir}/apt_get_count" ]]; then
  count="$(cat "${state_dir}/apt_get_count")"
fi
count=$((count + 1))
echo "$count" > "${state_dir}/apt_get_count"
case "${PWAPT_SCENARIO:-}" in
  apt_update_fail)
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
  missing_command)
    exit 127
    ;;
  malformed_policy)
    echo "Hit:1 http://archive.ubuntu.com/ubuntu resolute InRelease"
    exit 0
    ;;
  microsoft_only_index)
    echo "Get:1 https://packages.microsoft.com/ubuntu/26.04/prod resolute InRelease"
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
state_dir="${PWAPT_STATE_DIR:-/tmp/pwapt-state-default}"
count=0
if [[ -f "${state_dir}/apt_get_count" ]]; then
  count="$(cat "${state_dir}/apt_get_count")"
fi
pkg="${2:-}"
case "${PWAPT_SCENARIO:-}" in
  missing_candidates|  microsoft_only_index|missing_candidates|apt_update_err_lines)
    echo "  Candidate: (none)"
    exit 0
    ;;
  malformed_policy)
    echo "broken-output-no-candidate-line"
    exit 0
    ;;
  transient_then_ok)
    if [[ "$count" -lt 2 ]]; then
      echo "  Candidate: (none)"
      exit 0
    fi
    echo "  Candidate: 1:16.0.04-1build1"
    exit 0
    ;;
  *)
    echo "  Candidate: 1:16.0.04-1build1"
    exit 0
    ;;
esac
MOCK

cat >"${MOCK_BIN}/apt-config" <<'MOCK'
#!/usr/bin/env bash
echo 'APT::Update::Error-Mode "any";'
MOCK

chmod +x "${MOCK_BIN}/apt-get" "${MOCK_BIN}/apt-cache" "${MOCK_BIN}/apt-config"

# Link other commands from system paths (avoid resolving through MOCK_BIN itself).
for cmd in grep awk sed timeout; do
  sys_path="$(PATH="/usr/bin:/bin:/mingw64/bin" command -v "$cmd" 2>/dev/null || true)"
  if [[ -n "$sys_path" && "$sys_path" != "${MOCK_BIN}/${cmd}" ]]; then
    ln -sf "$sys_path" "${MOCK_BIN}/${cmd}"
  fi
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

export PWAPT_CMD_DIR="${MOCK_BIN}"
export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="apt_update_fail"
export PWAPT_MAX_ATTEMPTS=5
export PWAPT_TOTAL_BUDGET_SEC=1
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-010"
rm -rf "${PWAPT_STATE_DIR}"
mkdir -p "${PWAPT_STATE_DIR}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-010.out 2>/tmp/pwapt-010.err
rc=$?
set -e
if [[ "$rc" -eq 1 ]]; then
  echo "PWAPT-010: PASS exit=${rc}"
  pass=$((pass + 1))
else
  echo "PWAPT-010: FAIL expected_exit=1 actual_exit=${rc}"
  fail=$((fail + 1))
fi
export PWAPT_MAX_ATTEMPTS=3
export PWAPT_TOTAL_BUDGET_SEC=120

export PWAPT_CMD_DIR="${MOCK_BIN}/missing"
mkdir -p "${MOCK_BIN}/missing"
cat >"${MOCK_BIN}/missing/apt-get" <<'MOCK'
#!/usr/bin/env bash
exit 127
MOCK
chmod +x "${MOCK_BIN}/missing/apt-get"
ln -sf "$(command -v grep)" "${MOCK_BIN}/missing/grep"
ln -sf "$(command -v awk)" "${MOCK_BIN}/missing/awk"
ln -sf "$(command -v sed)" "${MOCK_BIN}/missing/sed"
export PWAPT_CMD_DIR="${MOCK_BIN}/missing"
export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="healthy"
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-011"
rm -rf "${PWAPT_STATE_DIR}"
mkdir -p "${PWAPT_STATE_DIR}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-011.out 2>/tmp/pwapt-011.err
rc=$?
set -e
if [[ "$rc" -eq 1 ]]; then
  echo "PWAPT-011: PASS exit=${rc}"
  pass=$((pass + 1))
else
  echo "PWAPT-011: FAIL expected_exit=1 actual_exit=${rc}"
  fail=$((fail + 1))
fi

export PWAPT_CMD_DIR="${MOCK_BIN}"
export PWAPT_TEST_ROOT="${FIXTURES}/healthy"
export PWAPT_SCENARIO="apt_update_err_lines"
export PWAPT_STATE_DIR="${ACTION_DIR}/tests/state-012"
rm -rf "${PWAPT_STATE_DIR}"
mkdir -p "${PWAPT_STATE_DIR}"
set +e
bash "$PREFLIGHT" >/tmp/pwapt-012.out 2>/tmp/pwapt-012.err
rc=$?
set -e
if [[ "$rc" -eq 1 ]]; then
  echo "PWAPT-012: PASS exit=${rc}"
  pass=$((pass + 1))
else
  echo "PWAPT-012: FAIL expected_exit=1 actual_exit=${rc}"
  fail=$((fail + 1))
fi

echo "PWAPT_SUMMARY pass=${pass} fail=${fail}"
if [[ "$fail" -ne 0 ]]; then
  exit 1
fi