#!/usr/bin/env bash
set -euo pipefail
monitor="$(dirname "$0")/test-memory.py"
"$monitor" python3 -c 'pass'
status=0
"$monitor" python3 -c 'raise SystemExit(19)' || status=$?
[[ $status == 19 ]]
status=0
"$monitor" python3 -c '
import os, signal, sys, time
signal.signal(signal.SIGQUIT, lambda *_: sys.exit(23))
os.kill(os.getppid(), signal.SIGQUIT)
time.sleep(5)
' || status=$?
[[ $status == 23 ]]
status=0
message=$(IT_MEMORY_MIB=16 "$monitor" python3 -c 'import time; payload = bytearray(32 << 20); time.sleep(5)' 2>&1) || status=$?
[[ $status == 137 && "$message" == *"limit 16 MiB"* ]]
status=0
IT_MEMORY_MIB=0 "$monitor" python3 -c 'pass' 2>/dev/null || status=$?
[[ $status == 1 ]]
echo "PASS: test memory limit, exit status and invalid configuration"
