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

# tidy_path PATH — PATH with its . and .. segments folded, so one library
# reached by two spellings is scanned once.
tidy_path() { # path
  local part parts=() segments=() IFS=/
  # read splits without the filename expansion an unquoted $1 would do.
  read -r -a segments <<<"$1"
  for part in "${segments[@]}"; do
    case "$part" in
      '' | .) ;;
      ..) if [[ ${#parts[@]} -gt 0 && "${parts[${#parts[@]} - 1]}" != .. ]]; then
            parts=("${parts[@]:0:${#parts[@]} - 1}")
          else
            parts+=(..)
          fi ;;
      *) parts+=("$part") ;;
    esac
  done
  [[ "$1" == /* ]] && printf /
  printf '%s\n' "${parts[*]}"
}

# literal_dollar marks a $ that quoting or an escape made plain text, so
# locate never reads it as a substitution; existing restores it on disk.
literal_dollar=$'\x01'

existing() { # path
  local path="${1//$literal_dollar/\$}"
  [[ -f "$path" ]] && tidy_path "$path"
}

# first_word TEXT — TEXT's first shell word with its quotes and escapes
# removed. A space inside quotes, after a backslash or inside $( ) is part of
# the word, so a quoted path with a space stays one path. A quoted or escaped $
# comes out as $literal_dollar.
first_word() { # text
  local text="$1" word="" nest="" c i
  for ((i = 0; i < ${#text}; i++)); do
    c="${text:i:1}"
    if [[ "${nest: -1}" == s ]]; then
      case "$c" in "'") nest="${nest%?}" ;; '$') word+="$literal_dollar" ;; *) word+="$c" ;; esac
      continue
    fi
    case "$c" in
      \\)
        # In double quotes a backslash escapes only these; before others it stays.
        if [[ "${nest: -1}" == d && "${text:i+1:1}" != [\$\`\"\\] ]]; then word+="$c"; fi
        i=$((i + 1))
        if [[ "${text:i:1}" == '$' ]]; then word+="$literal_dollar"; else word+="${text:i:1}"; fi ;;
      '"') if [[ "${nest: -1}" == d ]]; then nest="${nest%?}"; else nest+=d; fi ;;
      "'") if [[ "${nest: -1}" == d ]]; then word+="$c"; else nest+=s; fi ;;
      '$') if [[ "${text:i+1:1}" == "(" ]]; then nest+=c; word+='$('; i=$((i + 1)); else word+="$c"; fi ;;
      ')') if [[ "${nest: -1}" == c ]]; then nest="${nest%?}"; fi; word+="$c" ;;
      [[:space:]]) if [[ -z "$nest" ]]; then break; fi; word+="$c" ;;
      *) word+="$c" ;;
    esac
  done
  printf '%s' "$word"
}

# locate DIR WRITTEN — the file a source argument names, for a script in DIR.
# A path the scan can build is taken as written; one led by a variable it
# cannot expand is tried from the root and from DIR before any name lookup.
locate() { # dir written
  local dir="$1" word rest
  word="$(first_word "$2" | sed -E \
    -e 's#^\$\(cd \$\(dirname (\$0|\$\{?BASH_SOURCE(\[0\])?\}?)\) && pwd\)#@caller#' \
    -e 's#^\$\(dirname (\$0|\$\{?BASH_SOURCE(\[0\])?\}?)\)#@caller#' \
    -e 's#^\$\(git rev-parse --show-toplevel\)#@root#')"
  [[ "$word" == *.sh ]] || return 0
  case "$word" in
    @caller/*) existing "$dir/${word#@caller/}" ;;
    @root/*) existing "${word#@root/}" ;;
    /*) existing "$word" ;;
    *'$'*)
      rest="${word#*/}"
      if [[ "$word" == '$'*/* && "$rest" != *'$'* ]]; then
        { [[ "$rest" != ../* ]] && existing "$rest"; } || existing "$dir/$rest"
      fi
      ;;
    *) existing "$dir/$word" || existing "$word" ;;
  esac
  return 0
}

# sourced_libraries FILE — one line per file FILE sources: `lib<TAB>path`, or
# `miss<TAB>where` for a `.` or `source` command whose file the scan cannot find.
# Only a path the scan cannot build falls back to every tracked script of its name.
sourced_libraries() { # file
  local dir n written found name lib
  dir="$(dirname "$1")"
  while IFS=$'\t' read -r n written; do
    if [[ "$n" == end ]]; then
      printf 'miss\t%s: ends inside a quote or heredoc the scan could not close, so it may have missed a source line\n' "$1"
      continue
    fi
    if [[ "$n" == sub:* ]]; then
      printf 'miss\t%s:%s: sources a file the gate cannot follow; move the source out of the substitution or mark # source-ok: <reason>\n' "$1" "${n#sub:}"
      continue
    fi
    # A raw marker byte in the path or the caller's directory reads as a literal $;
    # one in an argument is harmless.
    name="$(first_word "$written")"
    if [[ "$dir" == *"$literal_dollar"* || "$name" != "$(first_word "${written//$literal_dollar/}")" ]]; then
      printf 'miss\t%s:%s: sources a path holding the control byte the scan marks a literal $ with; rename it\n' "$1" "$n"
      continue
    fi
    found="$(locate "$dir" "$written")"
    name="${name##*/}"
    if [[ -z "$found" && "$written" == *'$'* && "$name" == *.sh && "$name" != *'$'* ]]; then
      found="$(git ls-files -- "$name" "*/$name")"
    fi
    if [[ -z "$found" ]]; then
      printf 'miss\t%s:%s: sources %s, which the scan cannot find\n' "$1" "$n" "$written"
    else
      while IFS= read -r lib; do printf 'lib\t%s\n' "$lib"; done <<<"$found"
    fi
  done < <(LC_ALL=C awk '
    # Quote and $( ) state carries from line to line, as a string spanning lines
    # does, so a dot in prose or in an embedded program never reads as a command.
    function pop() { stack = substr(stack, 1, length(stack) - 1) }
    # walk S — move the state past S up to the first ; & | or ) outside quotes,
    # and return its index; past the end when there is none.
    function walk(s,   i, c, top) {
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        top = substr(stack, length(stack))
        if (top == "s") { if (c == "\047") pop(); continue }
        if (c == "\\") { i++; continue }
        if (c == "$" && substr(s, i + 1, 1) == "(") {
          if (match(substr(s, i + 2), command)) inner = 1
          stack = stack "c"
          i++
          continue
        }
        if (top == "d") { if (c == "\"") pop(); continue }
        if (c == "<" && substr(s, i, 3) ~ /^<<[^<]/ && substr(s, i - 1, 1) != "<" &&
            match(substr(s, i + 2), /^-?[[:space:]]*["\047]?[A-Za-z_][A-Za-z0-9_]*["\047]?/)) {
          pending = substr(s, i + 2, RLENGTH)
          i += 1 + RLENGTH
          dash = pending ~ /^-/
          gsub(/^-|[[:space:]"\047]/, "", pending)
          continue
        }
        if (c == "\047") { stack = stack "s"; continue }
        if (c == "\"") { stack = stack "d"; continue }
        if (c == "#" && (i == 1 || substr(s, i - 1, 1) ~ /[[:space:]]/)) { comment = substr(s, i); return length(s) + 1 }
        if (top == "c") {
          if (c ~ /[;&|(]/ && match(substr(s, i + 1), command)) inner = 1
          if (c == ")") pop()
          continue
        }
        if (c ~ /[;&|)]/) return i
      }
      return length(s) + 1
    }
    BEGIN { command = "^[[:space:]]*(([{(!]|(if|elif|then|else|while|until|do)[[:space:]])[[:space:]]*)*(\\.|source)[[:space:]]+[^[:space:]>=|&;]" }
    {
      if (heredoc != "") {
        line = $0
        if (dash) sub(/^\t+/, "", line)
        if (line == heredoc) heredoc = ""
        next
      }
      if (joined == "") at = NR
      line = joined $0
      if (match(line, /\\+$/) && RLENGTH % 2 == 1) { joined = substr(line, 1, length(line) - 1); next }
      joined = ""
      if (stack !~ /[sd]$/ && line ~ /^[[:space:]]*#/) { if (index(line, "source-ok:")) waive = 1; next }
      # The waiver counts only in a real comment, which walk finds outside quotes,
      # so the line is walked before anything it sources is printed.
      held = waive
      waive = 0
      comment = ""
      sourced = ""
      # A source inside $( ) runs under pipefail too, but its file is not one the
      # scan can follow, so it is refused rather than read.
      inner = stack ~ /c$/ && match(line, command)
      rest = line
      while (rest != "") {
        if (stack == "" && match(rest, command)) {
          rest = substr(rest, RLENGTH)
          end = walk(rest)
          sourced = sourced at "\t" substr(rest, 1, end - 1) "\n"
        } else {
          end = walk(rest)
        }
        rest = substr(rest, end + 1)
      }
      held = held || comment ~ /^#[[:space:]]*source-ok:/
      if (!held) printf "%s", sourced
      if (inner && !held) print "sub:" at "\t"
      heredoc = pending
      pending = ""
    }
    END { if (stack != "" || heredoc != "") print "end\t" }' "$1")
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