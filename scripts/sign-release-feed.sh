#!/usr/bin/env bash
# Sign only public advisory metadata. The release build receives the public key separately.
set -euo pipefail
if [[ $# != 4 || ! $2 =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ||
      ! $3 =~ ^(low|moderate|high|critical)$ || ! $4 =~ ^GHSA-[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}$ ]]; then
    echo "Usage: $0 ED25519_PRIVATE_KEY_FILE vMAJOR.MINOR.PATCH SEVERITY ADVISORY_ID" >&2
    exit 2
fi
payload=$(mktemp)
trap 'rm -f "$payload"' EXIT
jq -cn --arg version "$2" --arg severity "$3" --arg advisory "$4" \
    'now as $at | {version:$version, severity:$severity, advisory:$advisory,
                   issued:($at|todate), expires:($at+172800|todate)}' >"$payload"
signature=$(openssl pkeyutl -sign -rawin -in "$payload" -inkey "$1" | openssl base64 -A)
if [[ ! $signature =~ ^[A-Za-z0-9+/]{86}==$ ]]; then
    echo "Expected a 64-byte Ed25519 signature" >&2
    exit 1
fi
jq -cn --arg payload "$(openssl base64 -A -in "$payload")" --arg signature "$signature" '{payload:$payload,signature:$signature}'
