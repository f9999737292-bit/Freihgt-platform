#!/usr/bin/env bash
# Bounded APT index readiness check before Playwright --with-deps on Ubuntu GitHub runners.
# Does not install packages or mutate persistent APT configuration.
set -euo pipefail
set -o pipefail

readonly MAX_ATTEMPTS="${PWAPT_MAX_ATTEMPTS:-3}"
readonly PER_ATTEMPT_TIMEOUT="${PWAPT_PER_ATTEMPT_TIMEOUT_SEC:-90}"
readonly TOTAL_BUDGET_SEC="${PWAPT_TOTAL_BUDGET_SEC:-240}"
readonly BACKOFF_SEC=(0 5 12)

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

log() { printf '%s\n' "$*" >&2; }
die() { log "ERROR: $*"; exit 1; }

command_path() {
  local name=$1
  if [[ -n "${PWAPT_CMD_DIR:-}" && -x "${PWAPT_CMD_DIR}/${name}" ]]; then
    echo "${PWAPT_CMD_DIR}/${name}"
    return 0
  fi
  command -v "$name"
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
  # shellcheck source=/dev/null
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

ubuntu_official_source_patterns=(
  'archive\.ubuntu\.com'
  'security\.ubuntu\.com'
  'azure\.archive\.ubuntu\.com'
  'ports\.ubuntu\.com'
  '^URIs:.*ubuntu'
  '^Suites:.*ubuntu'
)

inspect_apt_source_configuration() {
  local hits=0
  local deb822_hits=0
  local list_file
  local pattern
  local f

  list_file="$(etc_apt_sources_list)"
  if [[ -f "$list_file" ]]; then
    for pattern in "${ubuntu_official_source_patterns[@]}"; do
      if grep -qE "$pattern" "$list_file" 2>/dev/null; then
        hits=1
        break
      fi
    done
  fi

  if [[ -d "$(etc_apt_sources_list_d)" ]]; then
    local sources_d
    sources_d="$(etc_apt_sources_list_d)"
    shopt -s nullglob
    for f in "${sources_d}"/*; do
      [[ -f "$f" ]] || continue
      for pattern in "${ubuntu_official_source_patterns[@]}"; do
        if grep -qE "$pattern" "$f" 2>/dev/null; then
          hits=1
          if [[ "$f" == *.sources ]]; then
            deb822_hits=1
          fi
          break
        fi
      done
    done
    shopt -u nullglob
  fi

  if [[ "$hits" -ne 1 ]]; then
    die "no trusted Ubuntu archive source found in active APT configuration (sources.list / deb822 .sources)"
  fi
  log "PWAPT: trusted Ubuntu APT sources present (deb822_sources_seen=${deb822_hits})"
}

apt_update_error_mode_flag() {
  if command -v apt-config >/dev/null 2>&1; then
    if apt-config dump APT::Update 2>/dev/null | grep -q 'Error-Mode'; then
      echo "-o APT::Update::Error-Mode=any"
      return 0
    fi
  fi
  echo ""
}

run_apt_update() {
  local apt_get err_mode log_file
  apt_get="$(command_path apt-get)"
  err_mode="$(apt_update_error_mode_flag)"
  log_file="${PWAPT_APT_UPDATE_LOG:-$(mktemp -t pwapt-apt-update.XXXXXX)}"
  local update_rc=0
  set +e
  # shellcheck disable=SC2086
  timeout "${PER_ATTEMPT_TIMEOUT}" "$apt_get" -o Acquire::Retries=2 ${err_mode} update 2>&1 | tee "$log_file"
  update_rc="${PIPESTATUS[0]:-$?}"
  set -e
  if [[ "$update_rc" -ne 0 ]]; then
    log "PWAPT: apt-get update failed (exit=${update_rc}, see ${log_file})"
    return 1
  fi
  if grep -qE '^Err:|^E: Failed to fetch|^E: Some index files failed to download' "$log_file"; then
    log "PWAPT: apt-get update reported fetch/index errors in output"
    return 1
  fi
  log "PWAPT: apt-get update completed without detected index errors"
  return 0
}

package_has_candidate() {
  local pkg=$1
  local apt_cache out candidate
  apt_cache="$(command_path apt-cache)"
  if ! out="$("$apt_cache" policy "$pkg" 2>/dev/null)"; then
    return 1
  fi
  candidate="$(printf '%s\n' "$out" | awk '/Candidate:/ {print $2; exit}')"
  if [[ -z "$candidate" || "$candidate" == "(none)" ]]; then
    log "PWAPT: package ${pkg} has no installation candidate"
    log "PWAPT: apt-cache policy ${pkg}:"
    log "$out"
    return 1
  fi
  return 0
}

validate_required_package_candidates() {
  local pkg
  for pkg in "${REQUIRED_FONT_PACKAGES[@]}"; do
    if ! package_has_candidate "$pkg"; then
      return 1
    fi
  done
  log "PWAPT: required font package candidates available (${#REQUIRED_FONT_PACKAGES[@]} checked)"
  return 0
}

attempt_readiness() {
  inspect_apt_source_configuration || return 1
  run_apt_update || return 1
  validate_required_package_candidates || return 1
}

main() {
  local start_ts now attempt sleep_sec
  start_ts=$(date +%s)
  require_commands
  validate_ubuntu_context

  for ((attempt = 1; attempt <= MAX_ATTEMPTS; attempt++)); do
    now=$(date +%s)
    if ((now - start_ts >= TOTAL_BUDGET_SEC)); then
      die "total preflight budget exhausted (${TOTAL_BUDGET_SEC}s)"
    fi
    sleep_sec="${BACKOFF_SEC[$((attempt - 1))]:-12}"
    if ((attempt > 1)); then
      log "PWAPT: retry backoff ${sleep_sec}s before attempt ${attempt}/${MAX_ATTEMPTS}"
      sleep "$sleep_sec"
      now=$(date +%s)
      if ((now - start_ts >= TOTAL_BUDGET_SEC)); then
        die "total preflight budget exhausted before attempt ${attempt}"
      fi
    fi
    log "PWAPT: readiness attempt ${attempt}/${MAX_ATTEMPTS}"
    if attempt_readiness; then
      log "PWAPT: readiness established on attempt ${attempt}"
      exit 0
    fi
    log "PWAPT: attempt ${attempt} failed"
  done
  die "APT readiness not established after ${MAX_ATTEMPTS} attempts"
}

main "$@"