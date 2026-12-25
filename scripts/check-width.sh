#!/usr/bin/env bash
# How many heavy steps of a local check run at once on this machine: one for
# each 8 GiB of memory past the first 8 GiB, which Docker and the desktop hold.
# One golangci pass or one composed typecheck alone needs 3–7 GiB, so a 16 GiB
# laptop runs one at a time and a 24 GiB laptop runs two.
#
# Usage: check-width.sh <most>
#   Prints a whole number from 1 to <most>.
# Env:
#   MEM_GIB  memory in GiB, in place of what the machine reports (mem-gib.sh)
set -euo pipefail

most="${1:?usage: check-width.sh <most>}"
[[ "$most" =~ ^[1-9][0-9]*$ ]] || { echo "check-width.sh: <most> must be a positive whole number, got '$most'" >&2; exit 2; }

gib="$(bash "$(dirname "$0")/mem-gib.sh")"

width=$(((gib - 8) / 8))
((width >= 1)) || width=1
((width <= most)) || width="$most"
echo "$width"
