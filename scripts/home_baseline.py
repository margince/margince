"""Freeze Home's source inventory from a Git commit. Run from the repository root."""

import argparse
import csv
import re
import subprocess
import sys
from pathlib import PurePosixPath

COMPOSE = "backend/internal/compose/"
MODULES = "backend/internal/modules/"
BRIEF = "frontend/src/features/brief/"
ATTENTION = COMPOSE + "attention/"
ROOTS = {
    BRIEF: "Home browser",
    ATTENTION: "Home and Worklist",
    COMPOSE + "sellerday/": "Daily evidence and publication",
    "backend/internal/shared/homereview/": "Review decisions",
    COMPOSE + "homeoutcome/": "Home actions",
}

# Whole files keep shared functions in a single account. A includes only
# replacement candidates. B also counts providers and writers that must survive.
SHARED = {
    COMPOSE: "briefevidenceseam briefjobs briefmailjobs briefseam capturejobs "
             "dealverdictinput dealverdictjudge dealverdictpass dealverdictrecheck "
             "dealverdictrecord exthome extjobs extjobsrun homedealscolleagues "
             "homedealsrows homedealsseam homedealssignals homeleadsseam "
             "homemilestones homeoutcomewiring homereviewcurrent homereviewer "
             "homeversioncompact mailworker morningchanges morningdigest "
             "morninghome morningmailview morningseats datatask_homerepair handlers_homerepair "
             "homerepairdeal homerepairdealapply homerepairestimate homerepairlabel "
             "homerepairlifecycle homerepairplan homerepairproposals homerepairprotocol "
             "homerepairreply homerepairsettlement homerepairsuggestions homerepairtasks "
             "homerepairverdict",
    COMPOSE + "dealstatus/": "homemail homerow homerules",
    MODULES + "activities/": "homeexcerpt homesources signatures",
    MODULES + "agents/": "approvals dispatch runner/home",
    MODULES + "ai/": "homebudget",
    MODULES + "contacts/": "homechannels homeleads",
    MODULES + "deals/": "homedeals verdictapply",
    "backend/internal/platform/jobs/": "binding health healthhistory",
    "backend/pkg/extension/": "home job subscription tool",
}
FILES = {folder + name + ".go" for folder, names in SHARED.items() for name in names.split()}


FILES.update("frontend/src/" + path for path in (
    "app/homeprefetch.ts", "components/homedealaction.tsx", "components/hostedworklist.tsx",
    "components/taskdetail.home.css", "components/taskdetail.home.tsx",
    "components/taskdetail.homefold.tsx", "lib/homedealrow.ts", "lib/homedeals.ts",
    "lib/homedone.ts", "lib/homerows.ts",
))
REVIEW = {
    COMPOSE + "homereviewer.go", COMPOSE + "homereviewcurrent.go",
    MODULES + "agents/runner/home.go", MODULES + "ai/homebudget.go",
}


def category(path, body):
    if re.search(r"(_gen\.go|\.generated\.)", path) or b"DO NOT EDIT" in body[:500]:
        return "generated"
    if re.search(r"(_test\.go|\.(test|spec|stories)\.|/(testdata|__tests__)/)", path):
        return "tests"
    if path.endswith(".md"):
        return "docs"
    if b"\0" in body:
        return "binary"
    return "product"


def replaceable(folder, name):
    if folder == ATTENTION:
        return name.startswith(("home", "brief")) or name == "revieworder.go"
    if folder == BRIEF:
        return name.startswith(("brief.", "daily.", "home")) and not name.startswith(
            ("brief.week", "brief.team", "home.outcome", "home.drawer", "home.queue")
        )
    return folder in (COMPOSE + "sellerday/", "backend/internal/shared/homereview/")


def git(*args):
    return subprocess.check_output(["git", *args]).decode().rstrip("\n")


def blobs(revision, paths):
    if any("\n" in path for path in paths):
        raise ValueError("Line breaks in paths are unsupported")
    queries = "".join(f"{revision}:{path}\n" for path in paths)
    response = subprocess.check_output(["git", "cat-file", "--batch"], input=queries.encode())
    offset = 0
    for path in paths:
        end = response.index(b"\n", offset)
        _, kind, length = response[offset:end].split()
        if kind != b"blob":
            raise ValueError(f"Expected file at {path}")
        offset = end + 1
        yield path, response[offset:offset + int(length)]
        offset += int(length) + 1


def read_files(revision, paths):
    tracked = git("ls-tree", "-r", "--name-only", "-z", revision).split("\0")
    return dict(blobs(revision, sorted(paths.intersection(tracked))))


def inventory(revision, target=None):
    frozen = set(git("ls-tree", "-r", "--name-only", "-z", revision, "--", *ROOTS, *sorted(FILES)).split("\0")) - {""}
    changed = set()
    if target:
        changed = set(git("diff", "--name-only", "--no-renames", "-z", revision, target).split("\0")) - {""}
    paths = frozen | changed
    before = read_files(revision, paths)
    after = read_files(target, paths) if target else before
    covered = set()
    for path in sorted(paths):
        root = next((folder for folder in ROOTS if path.startswith(folder)), None)
        scope = category(path, before.get(path, after.get(path, b"")))
        name = PurePosixPath(path)
        if scope == "product":
            if path in frozen:
                covered.add(root or path)
            scope = "A+B" if path not in frozen or path in REVIEW or replaceable(root, name.name) else "B"
        purpose = ROOTS.get(root, "Home review" if path in REVIEW else "Home and shared consumers")
        yield (revision, scope, purpose, str(name.parent), path, "*", target or revision,
               *size(before.get(path, b"")), *size(after.get(path, b"")))
    missing = set(ROOTS).union(FILES).difference(covered)
    if missing:
        raise ValueError(f"Missing handwritten source in {sorted(missing)}")


def size(body):
    lines = body.splitlines()
    return len(lines), sum(bool(line.strip()) for line in lines)


def commit(name):
    return git("rev-parse", "--verify", "--end-of-options", name + "^{commit}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("base")
    parser.add_argument("target", nargs="?")
    args = parser.parse_args()
    rows = list(inventory(commit(args.base), commit(args.target) if args.target else None))
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(("base", "scope", "consumer", "owner", "path", "symbols", "target",
                     "physical", "nonblank", "after_physical", "after_nonblank"))
    writer.writerows(rows)


if __name__ == "__main__":
    main()
