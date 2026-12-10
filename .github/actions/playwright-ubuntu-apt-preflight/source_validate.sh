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
  local host
  host="$(pwapt_uri_host "$uri")" || return 1
  if pwapt_is_supported_ubuntu_archive_host "$host"; then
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
      host="$(pwapt_uri_host "$uri")" || continue
      if pwapt_is_supported_ubuntu_archive_host "$host"; then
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