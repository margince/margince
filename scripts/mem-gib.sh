#!/usr/bin/env bash
# Prints this machine's memory in whole GiB, the one reading that sizes local
# checks: check-width.sh (lanes at once) and gate-slot.sh (gate runs at once).
#
# Usage: mem-gib.sh
# Env:
#   MEM_GIB  memory in GiB, in place of what the machine reports
set -euo pipefail

if [[ -n "${MEM_GIB:-}" ]]; then
	gib="$MEM_GIB"
elif bytes="$(sysctl -n hw.memsize 2>/dev/null)"; then
	gib=$((bytes / 1073741824))
elif [[ -r /proc/meminfo ]]; then
	# MemTotal leaves out what the kernel holds back, so it reads just under the
	# installed size; rounding up gives a 24 GiB machine the size macOS gives it.
	gib="$(awk '/^MemTotal:/ { print int(($2 + 1048575) / 1048576) }' /proc/meminfo)"
else
	gib=0
fi

[[ "$gib" =~ ^[0-9]+$ ]] || { echo "mem-gib.sh: memory must be whole GiB, got '$gib'" >&2; exit 2; }
# 10#: a leading zero would make bash read the number as octal.
echo $((10#$gib))
