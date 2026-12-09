#!/usr/bin/env bash
# dev-tunnel.sh — `make dev-tunnel`: a public https address for THIS worktree's
# dev stack, so Meta and Zalo can call its webhooks. It runs only when asked,
# stays in the foreground, and Ctrl-C closes it. scripts/dev-tunnel.mjs does the work.
set -euo pipefail

root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root_dir"
# shellcheck source=scripts/lib-devstate.sh
. scripts/lib-devstate.sh

slug="$(dev_resolve_slug "${1:-}")" || exit 1
for tool in node cloudflared; do
  if ! command -v "$tool" >/dev/null; then
    echo "dev-tunnel: $tool is not installed. Install it, then run make dev-tunnel again." >&2
    exit 1
  fi
done
exec node scripts/dev-tunnel.mjs "$(dev_state_dir "$slug")/env" "$slug" "$(command -v cloudflared)"
