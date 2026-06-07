#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: scripts/cleanup-veth.sh [--apply] [--include-bridge]

Find and delete husk test veth interfaces orphaned during networking work.

By default this is a dry run. Pass --apply to actually delete interfaces.

Matches:
  - host_if values from ./husk-state/pods/*/pod.json
  - interfaces named vh<8 hex chars> / vp<8 hex chars>

Options:
  --apply           actually delete matching interfaces
  --include-bridge  also delete husk0
  -h, --help        show this help
EOF
}

apply=false
include_bridge=false

for arg in "$@"; do
  case "$arg" in
    --apply) apply=true ;;
    --include-bridge) include_bridge=true ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown arg: $arg" >&2; usage >&2; exit 2 ;;
  esac
done

if ! command -v ip >/dev/null 2>&1; then
  echo "error: ip command not found" >&2
  exit 1
fi

if [[ $apply == true && ${EUID:-$(id -u)} -ne 0 ]]; then
  echo "error: --apply requires root; run with sudo" >&2
  exit 1
fi

names=()

# Interfaces recorded in husk pod state.
if compgen -G "./husk-state/pods/*/pod.json" >/dev/null; then
  while IFS= read -r name; do
    [[ -n "$name" ]] && names+=("$name")
  done < <(
    grep -ho '"host_if"[[:space:]]*:[[:space:]]*"[^"]*"' ./husk-state/pods/*/pod.json 2>/dev/null \
      | sed -E 's/.*"host_if"[[:space:]]*:[[:space:]]*"([^"]*)".*/\1/'
  )
fi

# Existing veths that look like names from the guide/code.
while IFS= read -r name; do
  clean=${name%%@*}
  if [[ $clean =~ ^v[hp]- ]] || [[ $clean =~ ^v[hp][0-9a-fA-F]{8}$ ]]; then
    names+=("$clean")
  fi
done < <(ip -o link show type veth | awk -F': ' '{print $2}')

# Deduplicate.
mapfile -t names < <(printf '%s\n' "${names[@]:-}" | awk 'NF && !seen[$0]++')

if [[ ${#names[@]} -eq 0 ]]; then
  echo "no husk-looking veth interfaces found"
else
  echo "veth interfaces to delete:"
  printf '  %s\n' "${names[@]}"

  if [[ $apply == true ]]; then
    for name in "${names[@]}"; do
      if ip link show "$name" >/dev/null 2>&1; then
        echo "deleting $name"
        ip link del "$name" || true
      else
        echo "skipping $name; not in current netns"
      fi
    done
  else
    echo
    echo "dry run only; pass --apply to delete"
  fi
fi

if [[ $include_bridge == true ]]; then
  if [[ $apply == true ]]; then
    if ip link show husk0 >/dev/null 2>&1; then
      echo "deleting bridge husk0"
      ip link del husk0
    else
      echo "bridge husk0 not found"
    fi
  else
    echo
    echo "would delete bridge husk0 if present"
  fi
fi
