#!/usr/bin/env bash
# check-early-pipe-readers.sh — fail on a pipeline in a pipefail script whose
# last reader stops before its writer is done (grep -q, grep -m, head, an awk or
# sed program that exits or quits). The writer then dies of SIGPIPE, the
# pipeline returns 141, and an `if`, `&&` or `set -e` reads that as the answer.
# Fix with a variable (`out="$(writer)"; grep -q x <<<"$out"`) or a reader that
# reads to the end (`sed -n 1p`, `grep ... >/dev/null`, awk without exit).
# A line that is safe for a reason a pattern cannot see carries
# `# early-pipe-ok: <reason>`.
#
# A library a pipefail script sources runs under that pipefail without setting
# it, so the scan follows each `.` or `source` to the file it names. A line
# whose file it cannot find fails, as an unread library would pass unseen; one
# that reads data rather than a script carries `# source-ok: <reason>`.
#
# Usage: check-early-pipe-readers.sh [file ...]   (default: every tracked *.sh)
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"

if [[ $# -gt 0 ]]; then
  files=("$@")
else
  files=()
  while IFS= read -r f; do files+=("$f"); done < <(git ls-files '*.sh')
fi

sets_pipefail() { # file
  grep -qE '^[[:space:]]*set[[:space:]]+-[a-zA-Z]*o[[:space:]]+pipefail|^[[:space:]]*set[[:space:]]+-o[[:space:]]+pipefail' "$1"
}

# sourced_libraries FILE — one line per file FILE sources: `lib<TAB>path`, or
# `miss<TAB>where` for a `.` or `source` line whose file the scan cannot find.
# A directory is a variable the scan cannot expand, so each *.sh name is looked
# up beside FILE, then among the tracked scripts; a name several carry scans all.
sourced_libraries() { # file
  local dir n name found lib
  dir="$(dirname "$1")"
  while IFS=$'\t' read -r n name; do
    if [[ -z "$name" ]]; then
      printf 'miss\t%s:%s: sources a file no *.sh name on the line names\n' "$1" "$n"
    elif [[ -f "$dir/$name" ]]; then
      printf 'lib\t%s\n' "$dir/$name"
    else
      found="$(git ls-files -- "$name" "*/$name")"
      if [[ -z "$found" ]]; then
        printf 'miss\t%s:%s: sources %s, found neither beside it nor in the tree\n' "$1" "$n" "$name"
      else
        while IFS= read -r lib; do printf 'lib\t%s\n' "$lib"; done <<<"$found"
      fi
    fi
  done < <(awk '
    /^[[:space:]]*#/ { if (index($0, "source-ok:")) waive = 1; next }
    # Each command on a line is held to its own span, up to the next command, so
    # a second `source "$var"` beside a named library is still a miss.
    {
      held = waive || index($0, "source-ok:")
      waive = 0
      if (held) next
      command = "([;&|{(!]|[;&|{(![:space:]](if|elif|then|else|while|until|do))[[:space:]]*(\\.|source)[[:space:]]+[^[:space:]<>=|&;]"
      rest = ";" $0
      if (!match(rest, command)) next
      do {
        rest = substr(rest, RSTART + RLENGTH - 1)
        more = match(rest, command)
        span = more ? substr(rest, 1, RSTART - 1) : rest
        named = 0
        while (match(span, /[A-Za-z0-9_.-]+\.sh([^A-Za-z0-9_]|$)/)) {
          name = substr(span, RSTART, RLENGTH)
          sub(/[^A-Za-z0-9_]$/, "", name)
          print NR "\t" name
          named = 1
          span = substr(span, RSTART + RLENGTH)
        }
        if (!named) print NR "\t"
      } while (more && match(rest, command))
    }' "$1")
}

scan=()
seen=$'\n'
enqueue() { # file
  case "$seen" in *$'\n'"$1"$'\n'*) return ;; esac
  seen+="$1"$'\n'
  scan+=("$1")
}
for f in "${files[@]}"; do
  [[ -f "$f" ]] && sets_pipefail "$f" && enqueue "$f"
done
unresolved=0
next=0
while [[ $next -lt ${#scan[@]} ]]; do
  while IFS=$'\t' read -r kind value; do
    if [[ "$kind" == lib ]]; then
      enqueue "$value"
    else
      echo "$value" >&2
      unresolved=1
    fi
  done < <(sourced_libraries "${scan[next]}")
  next=$((next + 1))
done

scanned=0
bad=0
for f in "${scan[@]+"${scan[@]}"}"; do
  scanned=$((scanned + 1))
  # Matches lines, not statements: a trailing `|` joins the next line, and a
  # quoted `|` inside a string can false-positive (waive it with early-pipe-ok).
  if ! awk -v file="$f" '
    function openquote(t,   n) { n = gsub(/'\''/, "", t); return n % 2 == 1 }
    function flag(n, text) { printf "%s:%d: %s\n", file, n, text; found = 1 }
    {
      line = $0
      if (line ~ /early-pipe-ok:/) { waive = 1 }
      if (line ~ /^[[:space:]]*#/) { next }
      if (carry != "") { cur = carry " " line; startn = carryn } else { cur = line; startn = NR }
      if (line ~ /\|[[:space:]]*\\?[[:space:]]*$/ && line !~ /\|\|[[:space:]]*\\?[[:space:]]*$/) { carry = cur; carryn = startn; next }
      # An awk or sed program is quoted and may span lines: keep reading until
      # its opening quote closes, so an exit on a later line is seen.
      if (match(cur, /\|[[:space:]]*(\\[[:space:]]*)?(awk|sed)[[:space:]]/) && openquote(substr(cur, RSTART)) && ++joined < 60) {
        carry = cur; carryn = startn; next
      }
      joined = 0
      carry = ""
      if (waive) { waive = 0; next }
      stmt = cur
      gsub(/\|\|/, "  ", stmt)
      if (stmt ~ /\|[[:space:]]*(\\[[:space:]]*)?(grep|egrep|fgrep)([[:space:]]+-[a-zA-Z]+)*[[:space:]]+(-[a-zA-Z]*[qm][a-zA-Z0-9]*|--quiet|--max-count[= ])/ ||
          stmt ~ /\|[[:space:]]*(\\[[:space:]]*)?head([[:space:]]|$)/ ||
          stmt ~ /\|[[:space:]]*(\\[[:space:]]*)?tar[[:space:]]+-?[a-zA-Z]*x/ ||
          stmt ~ /\|[[:space:]]*(\\[[:space:]]*)?(awk|sed)[[:space:]].*(exit|[;{][[:space:]]*q[[:space:]]*[;}'\''"]|\/q[;'\'']|[0-9]q['\''[:space:]])/) {
        flag(startn, cur)
      }
    }
    END { exit found ? 1 : 0 }
  ' "$f"; then
    bad=1
  fi
done

if [[ $scanned -eq 0 ]]; then
  echo "check-early-pipe-readers: scanned no pipefail script; the file census is empty, so a pass would mean nothing." >&2
  exit 1
fi
if [[ $unresolved -ne 0 ]]; then
  echo "check-early-pipe-readers: a \`.\` or \`source\` line above names no file the scan can read, so a library it loads would go unchecked. Name the *.sh file on the line, or mark a data file with # source-ok: <reason>." >&2
  exit 1
fi
if [[ $bad -ne 0 ]]; then
  echo "check-early-pipe-readers: a reader above stops before its writer finishes; under pipefail the writer dies of SIGPIPE and the pipeline reads as failed. Capture the output in a variable first, or use a reader that reads to the end." >&2
  exit 1
fi
echo "check-early-pipe-readers: $scanned pipefail scripts, no early-closing pipe readers"
