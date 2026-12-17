"""Sum elapsed job time for explicit, completed ci.yml attempts. Reads GitHub only."""

import argparse
import csv
from datetime import datetime
import json
import subprocess
import sys


def api(path):
    endpoint = "repos/margince/margince/actions/runs/" + path
    return json.loads(subprocess.check_output(["gh", "api", endpoint]))


def elapsed(row):
    return (
        datetime.fromisoformat(row["completed_at"])
        - datetime.fromisoformat(row["started_at"])
    ).total_seconds()


def attempt(spec):
    run, number = spec.split("/")
    if not run.isdecimal() or not number.isdecimal():
        raise ValueError("Specify each run as RUN_ID/ATTEMPT")
    path = f"{run}/attempts/{number}"
    meta = api(path)
    if meta["path"] != ".github/workflows/ci.yml" or meta["status"] != "completed":
        raise ValueError(f"{spec} must be a completed ci.yml attempt")
    jobs = []
    page = 1
    while True:
        response = api(f"{path}/jobs?per_page=100&page={page}")
        jobs.extend(response["jobs"])
        if len(jobs) >= response["total_count"] or not response["jobs"]:
            break
        page += 1
    if (
        not jobs
        or len(jobs) != response["total_count"]
        or len(set(j["id"] for j in jobs)) != len(jobs)
    ):
        raise ValueError(f"{spec} has an incomplete job inventory")
    active = [j for j in jobs if j["conclusion"] != "skipped"]
    if not active or any(
        not j.get("started_at") or not j.get("completed_at") for j in active
    ):
        raise ValueError(f"{spec} has missing job times")
    durations = [elapsed(j) for j in active]
    if min(durations) < 0:
        raise ValueError(f"{spec} has inconsistent job times")
    span = datetime.fromisoformat(
        max(j["completed_at"] for j in active)
    ) - datetime.fromisoformat(meta["run_started_at"])
    return [
        spec,
        meta["head_sha"],
        meta["event"],
        meta["conclusion"],
        len(active),
        len(jobs) - len(active),
        round(sum(durations) / 60, 3),
        round(span.total_seconds() / 60, 3),
    ]


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("attempts", nargs="+", help="RUN_ID/ATTEMPT")
    args = parser.parse_args()
    if len(set(args.attempts)) != len(args.attempts):
        parser.error("Duplicate attempt")
    rows = [attempt(spec) for spec in args.attempts]
    writer = csv.writer(sys.stdout)
    writer.writerow(
        [
            "attempt",
            "head",
            "event",
            "conclusion",
            "jobs",
            "skipped",
            "runner_min",
            "elapsed_min",
        ]
    )
    writer.writerows(rows)
    print(f"Total runner minutes {sum(r[-2] for r in rows):.3f}", file=sys.stderr)
