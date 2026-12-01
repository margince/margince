#!/usr/bin/env bash
# Listing changed directories aborts on integration-only packages. The unit
# dependency graph keeps backend and tool test binaries in the census.
set -euo pipefail

root="$(git rev-parse --show-toplevel)"
base="$(git merge-base "$1" HEAD)"
changes="$(mktemp)"
graph="$(mktemp)"
trap 'rm -f "$changes" "$graph"' EXIT

git -C "$root" diff --name-only -z "$base" -- '*.go' > "$changes"
git -C "$root" ls-files --others --exclude-standard -z -- '*.go' >> "$changes"
[[ -s "$changes" ]] || exit 0
go list -deps -test -json ./... ./tools/... > "$graph"

python3 - "$root" "$changes" "$graph" <<'PY'
import json
import os
import pathlib
import sys

root, changes, graph = sys.argv[1:]
changed_dirs = {
    os.path.realpath(os.path.dirname(os.path.join(root, os.fsdecode(path))))
    for path in pathlib.Path(changes).read_bytes().split(b"\0") if path
}
body = pathlib.Path(graph).read_text()
decoder = json.JSONDecoder()
packages = []
offset = 0
while offset < len(body):
    if body[offset].isspace():
        offset += 1
        continue
    package, offset = decoder.raw_decode(body, offset)
    packages.append(package)


def original_import_path(path):
    return path.split(" [", 1)[0]


changed_packages = {
    original_import_path(package["ImportPath"])
    for package in packages
    if package.get("Dir") and os.path.realpath(package["Dir"]) in changed_dirs
}
selected = set()
for package in packages:
    path = package["ImportPath"]
    if not path.endswith(".test"):
        continue
    owner = path.removesuffix(".test")
    if owner in changed_packages or any(original_import_path(dependency) in changed_packages for dependency in package.get("Deps", [])):
        selected.add(owner)
if selected:
    print("\n".join(sorted(selected)))
PY
