#!/usr/bin/env python3
"""Run one Go test binary with a process limit independent of Go's GC."""

import ctypes
import os
import signal
import subprocess
import sys
from pathlib import Path

MIB = 1024 * 1024


def footprint(pid):
    if sys.platform == "darwin":
        # rusage_info_v0 in sys/resource.h starts with a UUID and ten uint64s.
        # ri_phys_footprint includes compressed pages that RSS misses.
        usage = (ctypes.c_uint64 * 12)()
        if libc.proc_pid_rusage(pid, 0, ctypes.byref(usage)) != 0:
            raise OSError(ctypes.get_errno(), "proc_pid_rusage")
        return usage[9]
    if sys.platform.startswith("linux"):
        fields = Path(f"/proc/{pid}/status").read_text().splitlines()
        return 1024 * sum(int(line.split()[1]) for line in fields
                          if line.startswith(("VmRSS:", "VmSwap:")))
    return 1024 * int(subprocess.check_output(["ps", "-o", "rss=", "-p", str(pid)]))


if sys.platform == "darwin":
    libc = ctypes.CDLL(None, use_errno=True)


def run(command, limit):
    pending = None

    def interrupted(signum, _frame):
        nonlocal pending
        pending = signum

    for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGQUIT, signal.SIGHUP):
        signal.signal(sig, interrupted)
    child = subprocess.Popen(command)
    try:
        while child.poll() is None:
            if pending is not None:
                child.send_signal(pending)
                try:
                    child.wait(timeout=1)
                except subprocess.TimeoutExpired:
                    return 128 + pending
                break
            try:
                used = footprint(child.pid)
            except (OSError, ValueError, subprocess.CalledProcessError):
                # A child can lose its process counters just before waitpid.
                child.wait(timeout=1)
                break
            if used >= limit * MIB:
                child.kill()
                print(f"FAIL: {Path(command[0]).name} used {used // MIB} MiB "
                      f"(limit {limit} MiB). Run a smaller group with RUN.", file=sys.stderr)
                return 137
            try:
                child.wait(timeout=0.2)
            except subprocess.TimeoutExpired:
                continue
        return child.returncode if child.returncode >= 0 else 128 - child.returncode
    finally:
        if child.poll() is None:
            child.kill()
        child.wait()


if __name__ == "__main__":
    value = os.environ.get("IT_MEMORY_MIB", "6144")
    if not value.isascii() or not value.isdecimal() or int(value) < 1:
        sys.exit("IT_MEMORY_MIB must be a positive number of MiB")
    sys.exit(run(sys.argv[1:], int(value)))
