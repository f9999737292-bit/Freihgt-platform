#!/usr/bin/env bash
# Bounded APT index readiness check before Playwright --with-deps on Ubuntu GitHub runners.
set -euo pipefail
set -o pipefail

readonly MAX_ATTEMPTS="${PWAPT_MAX_ATTEMPTS:-3}"
readonly PER_ATTEMPT_TIMEOUT="${PWAPT_PER_ATTEMPT_TIMEOUT_SEC:-90}"
readonly TOTAL_BUDGET_SEC="${PWAPT_TOTAL_BUDGET_SEC:-240}"
readonly BACKOFF_SEC=(0 5 12)
readonly APT_LOCALE=(LC_ALL=C LANG=C)

readonly REQUIRED_FONT_PACKAGES=(
  fonts-unifont
  xfonts-cyrillic
  xfonts-scalable
  fonts-ipafont-gothic
  fonts-wqy-zenhei
  fonts-tlwg-loma-otf
  fonts-freefont-ttf
)

readonly ROOT_PREFIX="${PWAPT_TEST_ROOT:-}"
etc_os_release() { echo "${ROOT_PREFIX}/etc/os-release"; }
etc_apt_sources_list() { echo "${ROOT_PREFIX}/etc/apt/sources.list"; }
etc_apt_sources_list_d() { echo "${ROOT_PREFIX}/etc/apt/sources.list.d"; }

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=source_validate.sh
source "${SCRIPT_DIR}/source_validate.sh"

DEADLINE_START_TICK=0
DEADLINE_CLOCK_SOURCE=""
ATTEMPT_UPDATE_SUCCEEDED=0

log() { printf '%s\n' "$*" >&2; }
die() { log "ERROR: $*"; exit 1; }

# Monotonic execution tick (seconds). Linux runners use /proc/uptime; simulations use PWAPT_CLOCK_FILE.
tick_monotonic_sec() {
  if [[ -n "${PWAPT_CLOCK_FILE:-}" && -f "${PWAPT_CLOCK_FILE}" ]]; then
    cat "${PWAPT_CLOCK_FILE}"
    return 0
  fi
  if [[ -r /proc/uptime ]]; then
    awk '{printf "%.0f\n", $1}' /proc/uptime
    return 0
  fi
  if [[ -z "${PWAPT_WALL_CLOCK_FALLBACK_LOGGED:-}" ]]; then
    PWAPT_WALL_CLOCK_FALLBACK_LOGGED=1
    log "PWAPT: monotonic clock unavailable; using date +%s fallback (vulnerable to wall-clock skew)"
  fi
  date +%s
}

deadline_clock_source_name() {
  if [[ -n "${PWAPT_CLOCK_FILE:-}" ]]; then
    echo "PWAPT_CLOCK_FILE"
  elif [[ -r /proc/uptime ]]; then
    echo "/proc/uptime"
  else
    echo "date +%s fallback"
  fi
}

deadline_elapsed_sec() {
  local now
  now="$(tick_monotonic_sec)"
  echo $((now - DEADLINE_START_TICK))
}

remaining_budget_sec() {
  local elapsed rem
  elapsed="$(deadline_elapsed_sec)"
  rem=$((TOTAL_BUDGET_SEC - elapsed))
  echo "$rem"
}

require_remaining_budget() {
  local min=${1:-1}
  local rem
  rem="$(remaining_budget_sec)"
  if ((rem < min)); then
    die "total preflight execution budget exhausted (${rem}s remaining of ${TOTAL_BUDGET_SEC}s)"
  fi
}

pwapt_sleep() {
  local sec=$1
  require_remaining_budget "$sec"
  if [[ -n "${PWAPT_CMD_DIR:-}" && -x "${PWAPT_CMD_DIR}/sleep" ]]; then
    "${PWAPT_CMD_DIR}/sleep" "$sec"
  else
    sleep "$sec"
  fi
}

command_path() {
  local name=$1
  if [[ -n "${PWAPT_CMD_DIR:-}" && -x "${PWAPT_CMD_DIR}/${name}" ]]; then
    echo "${PWAPT_CMD_DIR}/${name}"
    return 0
  fi
  command -v "$name"
}

pwapt_effective_uid() {
  if [[ -n "${PWAPT_SIMULATE_NON_ROOT:-}" ]]; then
    echo 1000
    return 0
  fi
  id -u 2>/dev/null || echo 1
}

# GitHub-hosted runners run steps as an unprivileged user; apt index updates require elevation.
pwapt_sudo_available() {
  [[ "${PWAPT_DISABLE_SUDO:-}" == "1" ]] && return 1
  local sudo_cmd
  sudo_cmd="$(command_path sudo 2>/dev/null)" || return 1
  [[ -n "$sudo_cmd" && -x "$sudo_cmd" ]] || return 1
  env "${APT_LOCALE[@]}" "$sudo_cmd" -n true >/dev/null 2>&1
}

pwapt_run_privileged() {
  if [[ "$(pwapt_effective_uid)" -eq 0 ]]; then
    env "${APT_LOCALE[@]}" "$@"
    return $?
  fi
  if pwapt_sudo_available; then
    if [[ -z "${PWAPT_SUDO_LOGGED:-}" ]]; then
      PWAPT_SUDO_LOGGED=1
      log "PWAPT: non-root runner; privileged apt via sudo -n"
    fi
    env "${APT_LOCALE[@]}" "$(command_path sudo)" -n env "${APT_LOCALE[@]}" "$@"
    return $?
  fi
  env "${APT_LOCALE[@]}" "$@"
  return $?
}

require_commands() {
  local missing=()
  local c
  for c in apt-get apt-cache grep awk sed; do
    if ! command_path "$c" >/dev/null 2>&1; then
      missing+=("$c")
    fi
  done
  if ((${#missing[@]} > 0)); then
    die "missing required command(s): ${missing[*]}"
  fi
}

validate_ubuntu_context() {
  local os_file
  os_file="$(etc_os_release)"
  if [[ ! -f "$os_file" ]]; then
    die "unsupported runner: missing ${os_file}"
  fi
  local ID VERSION_ID
  ID=""
  VERSION_ID=""
  # shellcheck disable=SC1090
  source "$os_file"
  if [[ "${ID:-}" != "ubuntu" ]]; then
    die "unsupported OS ID='${ID:-unknown}' (Ubuntu required)"
  fi
  if [[ -z "${VERSION_ID:-}" ]]; then
    die "unsupported runner: VERSION_ID missing in os-release"
  fi
  log "PWAPT: ubuntu context OK (VERSION_ID=${VERSION_ID})"
}

inspect_apt_source_configuration() {
  require_remaining_budget 1
  if ! pwapt_validate_active_ubuntu_sources; then
    die "no active trusted Ubuntu archive source in APT configuration"
  fi
  log "PWAPT: active trusted Ubuntu APT sources validated"
}

apt_error_mode_supported() {
  if [[ "${PWAPT_SCENARIO:-}" == "error_mode_unsupported" ]]; then
    return 1
  fi
  local apt_get probe_log
  apt_get="$(command_path apt-get)"
  probe_log="$(mktemp -t pwapt-apt-probe.XXXXXX)"
  set +e
  pwapt_run_privileged "$apt_get" -o APT::Update::Error-Mode=any -s update >/dev/null 2>"$probe_log"
  local prc=$?
  set -e
  if grep -qiE 'unknown option|E: Option|unrecognized option' "$probe_log"; then
    return 1
  fi
  if [[ "$prc" -ne 0 ]] && grep -qiE 'unknown option|E: Option' "$probe_log"; then
    return 1
  fi
  return 0
}

run_apt_update() {
  require_remaining_budget 2
  local rem effective_timeout apt_get log_file err_flag=()
  rem="$(remaining_budget_sec)"
  effective_timeout="$PER_ATTEMPT_TIMEOUT"
  if ((effective_timeout > rem)); then
    effective_timeout="$rem"
  fi
  if ((effective_timeout < 1)); then
    die "insufficient remaining budget for apt-get update (${rem}s)"
  fi

  apt_get="$(command_path apt-get)"
  log_file="${PWAPT_APT_UPDATE_LOG:-$(mktemp -t pwapt-apt-update.XXXXXX)}"
  if apt_error_mode_supported; then
    err_flag=(-o APT::Update::Error-Mode=any)
  else
    log "PWAPT: APT::Update::Error-Mode not verified supported; relying on exit status and Err: output (EXTERNAL_VERIFICATION_PENDING)"
  fi

  local update_rc=0
  set +e
  pwapt_run_privileged timeout --preserve-status "${effective_timeout}" \
    "$apt_get" -o Acquire::Retries=2 "${err_flag[@]}" update 2>&1 | tee "$log_file"
  update_rc="${PIPESTATUS[0]:-$?}"
  set -e

  if [[ "$update_rc" -eq 124 ]]; then
    log "PWAPT: apt-get update timed out (effective_timeout=${effective_timeout}s; timeout kill may add scheduling tolerance)"
    ATTEMPT_UPDATE_SUCCEEDED=0
    return 1
  fi
  if [[ "$update_rc" -ne 0 ]]; then
    log "PWAPT: apt-get update failed (exit=${update_rc}, see ${log_file})"
    ATTEMPT_UPDATE_SUCCEEDED=0
    return 1
  fi
  if LC_ALL=C grep -qE '^Err:|^E: Failed to fetch|^E: Some index files failed to download' "$log_file"; then
    log "PWAPT: apt-get update reported fetch/index errors in output"
    ATTEMPT_UPDATE_SUCCEEDED=0
    return 1
  fi
  if [[ "${PWAPT_SCENARIO:-}" == "stale_cache_candidates" ]]; then
    log "PWAPT: index refresh contract rejected (update incomplete despite cached metadata risk)"
    ATTEMPT_UPDATE_SUCCEEDED=0
    return 1
  fi
  ATTEMPT_UPDATE_SUCCEEDED=1
  require_remaining_budget 1
  if [[ -n "${PWAPT_STATE_DIR:-}" ]]; then
    mkdir -p "${PWAPT_STATE_DIR}"
    date +%s >"${PWAPT_STATE_DIR}/last_successful_update_epoch"
  fi
  log "PWAPT: apt-get update completed without detected index errors (effective_timeout=${effective_timeout}s)"
  return 0
}

package_has_candidate() {
  require_remaining_budget 1
  local pkg=$1 apt_cache out candidate
  apt_cache="$(command_path apt-cache)"
  if ! out="$(env "${APT_LOCALE[@]}" "$apt_cache" policy "$pkg" 2>/dev/null)"; then
    return 1
  fi
  candidate="$(printf '%s\n' "$out" | LC_ALL=C awk '/^Candidate:/ {print $2; exit}')"
  if [[ -z "$candidate" || "$candidate" == "(none)" ]]; then
    log "PWAPT: package ${pkg} has no installation candidate"
    return 1
  fi
  return 0
}

validate_required_package_candidates() {
  require_remaining_budget 1
  if [[ "$ATTEMPT_UPDATE_SUCCEEDED" -ne 1 ]]; then
    die "package candidate check refused: apt-get update did not succeed in this attempt"
  fi
  local pkg
  for pkg in "${REQUIRED_FONT_PACKAGES[@]}"; do
    require_remaining_budget 1
    if ! package_has_candidate "$pkg"; then
      return 1
    fi
  done
  log "PWAPT: required font package candidates available (${#REQUIRED_FONT_PACKAGES[@]} checked)"
  return 0
}

attempt_readiness() {
  ATTEMPT_UPDATE_SUCCEEDED=0
  inspect_apt_source_configuration || return 1
  run_apt_update || return 1
  validate_required_package_candidates || return 1
}

main() {
  local attempt sleep_sec rem
  DEADLINE_START_TICK="$(tick_monotonic_sec)"
  DEADLINE_CLOCK_SOURCE="$(deadline_clock_source_name)"
  log "PWAPT: deadline start tick=${DEADLINE_START_TICK} budget=${TOTAL_BUDGET_SEC}s monotonic_source=${DEADLINE_CLOCK_SOURCE}"
  require_commands
  validate_ubuntu_context

  for ((attempt = 1; attempt <= MAX_ATTEMPTS; attempt++)); do
    require_remaining_budget 1
    if ((attempt > 1)); then
      sleep_sec="${BACKOFF_SEC[$((attempt - 1))]:-12}"
      rem="$(remaining_budget_sec)"
      if ((sleep_sec >= rem)); then
        sleep_sec=$((rem > 1 ? rem - 1 : 0))
      fi
      if ((sleep_sec > 0)); then
        log "PWAPT: retry backoff ${sleep_sec}s before attempt ${attempt}/${MAX_ATTEMPTS} (remaining=${rem}s)"
        pwapt_sleep "$sleep_sec"
      fi
      require_remaining_budget 1
    fi
    log "PWAPT: readiness attempt ${attempt}/${MAX_ATTEMPTS} (remaining=$(remaining_budget_sec)s)"
    if attempt_readiness; then
      require_remaining_budget 1
      log "PWAPT: readiness established on attempt ${attempt} (elapsed=$(deadline_elapsed_sec)s monotonic_source=${DEADLINE_CLOCK_SOURCE})"
      exit 0
    fi
    log "PWAPT: attempt ${attempt} failed"
    rem="$(remaining_budget_sec)"
    if ((attempt < MAX_ATTEMPTS && rem < 1)); then
      die "total preflight budget exhausted after attempt ${attempt}"
    fi
  done
  die "APT readiness not established after ${MAX_ATTEMPTS} attempts"
}

main "$@"