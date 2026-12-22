#!/usr/bin/env bash
# How many heavy steps of a local check run at once on this machine: one for
# each 8 GiB of memory past the first 8 GiB, which Docker and the desktop hold.
# One golangci pass or one composed typecheck alone needs 3–7 GiB, so a 16 GiB
# laptop runs one at a time and a 24 GiB laptop runs two.
#
# Usage: check-width.sh <most>
#   Prints a whole number from 1 to <most>.
# Env:
#   CHECK_WIDTH_MEM_GIB  memory in GiB, in place of what the machine reports
set -euo pipefail

most="${1:?usage: check-width.sh <most>}"
[[ "$most" =~ ^[1-9][0-9]*$ ]] || { echo "check-width.sh: <most> must be a positive whole number, got '$most'" >&2; exit 2; }

mem_gib() {
	if [[ -n "${CHECK_WIDTH_MEM_GIB:-}" ]]; then
		echo "$CHECK_WIDTH_MEM_GIB"
	elif bytes="$(sysctl -n hw.memsize 2>/dev/null)"; then
		echo $((bytes / 1073741824))
	elif [[ -r /proc/meminfo ]]; then
		# MemTotal leaves out what the kernel holds back, so it reads just under the
		# installed size; rounding up gives a 24 GiB machine the width macOS gives it.
		awk '/^MemTotal:/ { print int(($2 + 1048575) / 1048576) }' /proc/meminfo
	else
		echo 0
	fi
}

gib="$(mem_gib)"
[[ "$gib" =~ ^[0-9]+$ ]] || { echo "check-width.sh: memory must be whole GiB, got '$gib'" >&2; exit 2; }

# 10#: a leading zero would make bash read the number as octal.
width=$(((10#$gib - 8) / 8))
((width >= 1)) || width=1
((width <= most)) || width="$most"
echo "$width"
