#!/usr/bin/env bash
# Active APT source validation (traditional + deb822). Sourced by preflight.sh — not executed standalone.
# Does not eval source content or modify APT configuration.

# Return 0 if hostname is a supported official Ubuntu archive mirror (not substring spoof).
pwapt_is_supported_ubuntu_archive_host() {
  local host=$1
  host="${host,,}"
  case "$host" in
    archive.ubuntu.com | security.ubuntu.com | azure.archive.ubuntu.com | ports.ubuntu.com)
      return 0
      ;;
  esac
  if [[ "$host" =~ ^[a-z][a-z]\.archive\.ubuntu\.com$ ]]; then
    return 0
  fi
  # GitHub-hosted Ubuntu runners (AWS) use regional EC2 archive mirrors in apt-mirrors.txt.
  if [[ "$host" =~ ^[a-z0-9-]+\.ec2\.archive\.ubuntu\.com$ ]]; then
    return 0
  fi
  return 1
}

etc_apt_apt_mirrors_txt() { echo "${ROOT_PREFIX}/etc/apt/apt-mirrors.txt"; }

pwapt_validate_apt_mirror_list_file() {
  local file=$1
  local line url host
  [[ -f "$file" && -r "$file" ]] || return 1
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line%%#*}"
    line="$(printf '%s' "$line" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
    [[ -z "$line" ]] && continue
    url="${line%%[[:space:]]*}"
    host="$(pwapt_uri_host "$url")" || continue
    if pwapt_is_supported_ubuntu_archive_host "$host"; then
      return 0
    fi
  done <"$file"
  return 1
}

# Trusted when URI is a direct official archive or GitHub runner mirror+file indirection.
pwapt_uri_is_trusted_archive() {
  local uri=$1
  if [[ "$uri" =~ ^mirror\+file: ]]; then
    local path="${uri#mirror+file:}"
    [[ "$path" == /* ]] || return 1
    local mirror_file="${ROOT_PREFIX}${path}"
    pwapt_validate_apt_mirror_list_file "$mirror_file"
    return $?
  fi
  local host
  host="$(pwapt_uri_host "$uri")" || return 1
  if pwapt_is_supported_ubuntu_archive_host "$host"; then
    return 0
  fi
  return 1
}

pwapt_uri_host() {
  local uri=$1
  local host
  host="$(printf '%s\n' "$uri" | sed -E 's#^[a-zA-Z0-9+.-]+://([^/:]+).*#\1#')"
  if [[ -z "$host" || "$host" == "$uri" ]]; then
    return 1
  fi
  printf '%s\n' "$host"
}

pwapt_validate_traditional_line() {
  local line=$1
  line="${line%%#*}"
  line="$(printf '%s' "$line" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
  [[ -z "$line" ]] && return 2
  if [[ ! "$line" =~ ^deb ]]; then
    return 2
  fi
  local type uri suite
  read -r type uri suite _ <<<"$line"
  [[ "$type" != "deb" && "$type" != "deb-src" ]] && return 2
  [[ -z "$uri" || -z "$suite" ]] && return 1
  if pwapt_uri_is_trusted_archive "$uri"; then
    return 0
  fi
  return 1
}

pwapt_validate_traditional_file() {
  local file=$1
  local line
  local active=1
  while IFS= read -r line || [[ -n "$line" ]]; do
    pwapt_validate_traditional_line "$line"
    case $? in
      0) active=0 ;;
      1) return 1 ;;
    esac
  done <"$file"
  return "$active"
}

pwapt_validate_deb822_file() {
  local file=$1
  local stanza_enabled="" stanza_types="" stanza_uris="" stanza_suites=""
  local line key val host uri
  local found_active=1

  flush_stanza() {
    if [[ "${stanza_enabled:-yes}" == "no" ]]; then
      stanza_enabled="" stanza_types="" stanza_uris="" stanza_suites=""
      return 0
    fi
    if [[ -z "$stanza_types" || -z "$stanza_uris" || -z "$stanza_suites" ]]; then
      stanza_enabled="" stanza_types="" stanza_uris="" stanza_suites=""
      return 0
    fi
    if [[ "$stanza_types" != *deb* ]]; then
      stanza_enabled="" stanza_types="" stanza_uris="" stanza_suites=""
      return 0
    fi
    for uri in $stanza_uris; do
      if pwapt_uri_is_trusted_archive "$uri"; then
        found_active=0
        break
      fi
    done
    stanza_enabled="" stanza_types="" stanza_uris="" stanza_suites=""
    return 0
  }

  while IFS= read -r line || [[ -n "$line" ]]; do
    line="$(printf '%s' "$line" | sed 's/[[:space:]]*$//')"
    if [[ -z "$line" ]]; then
      flush_stanza
      continue
    fi
    if [[ "$line" =~ ^# ]]; then
      continue
    fi
    key="${line%%:*}"
    val="${line#*:}"
    val="$(printf '%s' "$val" | sed 's/^[[:space:]]*//')"
    key="${key,,}"
    case "$key" in
      enabled) stanza_enabled="${val,,}" ;;
      types) stanza_types="$val" ;;
      uris) stanza_uris="$val" ;;
      suites) stanza_suites="$val" ;;
    esac
  done <"$file"
  flush_stanza
  return "$found_active"
}

pwapt_validate_active_ubuntu_sources() {
  local root_list list_d f
  local any_active=1
  root_list="$(etc_apt_sources_list)"
  if [[ -f "$root_list" ]]; then
    pwapt_validate_traditional_file "$root_list" && any_active=0
  fi
  list_d="$(etc_apt_sources_list_d)"
  if [[ -d "$list_d" ]]; then
    shopt -s nullglob
    for f in "${list_d}"/*; do
      [[ -f "$f" ]] || continue
      case "$f" in
        *.list)
          pwapt_validate_traditional_file "$f" && any_active=0
          ;;
        *.sources)
          pwapt_validate_deb822_file "$f" && any_active=0
          ;;
      esac
    done
    shopt -u nullglob
  fi
  if [[ "$any_active" -ne 0 ]]; then
    return 1
  fi
  return 0
}

# Sanitized layout hint for hosted logs (basenames and layout class only).
pwapt_summarize_active_source_layout() {
  local root_list list_d f line key val
  local traditional_active=0 deb822_mirror_file=0 deb822_direct=0
  root_list="$(etc_apt_sources_list)"
  if [[ -f "$root_list" && -s "$root_list" ]]; then
    traditional_active=1
  fi
  list_d="$(etc_apt_sources_list_d)"
  if [[ -d "$list_d" ]]; then
    shopt -s nullglob
    for f in "${list_d}"/*.sources "${list_d}"/*.list; do
      [[ -f "$f" ]] || continue
      case "$f" in
        *.sources)
          while IFS= read -r line || [[ -n "$line" ]]; do
            [[ "$line" =~ ^# || -z "${line// }" ]] && continue
            key="${line%%:*}"
            val="${line#*:}"
            val="$(printf '%s' "$val" | sed 's/^[[:space:]]*//')"
            [[ "${key,,}" == "uris" ]] || continue
            if [[ "$val" == *"mirror+file:"* ]]; then
              deb822_mirror_file=1
            elif [[ "$val" == http://* || "$val" == https://* ]]; then
              deb822_direct=1
            fi
          done <"$f"
          ;;
        *.list)
          traditional_active=1
          ;;
      esac
    done
    shopt -u nullglob
  fi
  if ((deb822_mirror_file)); then
    printf '%s\n' "deb822_mirror_file"
  elif ((deb822_direct)); then
    printf '%s\n' "deb822_direct_archive"
  elif ((traditional_active)); then
    printf '%s\n' "traditional_sources_list"
  else
    printf '%s\n' "unknown"
  fi
}