"""Replay identical first-parent diffs against two committed source trees."""

import argparse
import contextlib
import csv
import gzip
import importlib.util
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import time
from collections import Counter

HERE = Path(__file__).resolve().parent
TOOLS = HERE.parents[1]
REFERENCE = json.loads((HERE / "reference.json").read_text())
MODES = ("standard", "focus", "smoke")
ORIGINAL = "d1aa11adb9"
GATES = "backend/gates"


def git(*args):
    return subprocess.check_output(["git", *args]).decode().strip()


def revision(ref):
    return git("rev-parse", "--verify", "--end-of-options", ref + "^{commit}")


def cases(fresh, count, files):
    oldest = revision(ORIGINAL)
    original = git("rev-list", "--first-parent", "-n", "50", oldest).splitlines()
    if len(original) != 50:
        raise ValueError("Fetch the full history for the original 50 changes")
    recent = git(
        "rev-list", "--first-parent", "-n", str(count), fresh, "^" + oldest
    ).splitlines()
    for sample, commits in (("original", original), ("fresh", recent)):
        for commit in commits:
            paths = subprocess.check_output(
                [
                    "git",
                    "diff",
                    "--no-renames",
                    "--name-only",
                    "-z",
                    commit + "^1",
                    commit,
                    "--",
                ]
            )
            yield sample, commit, sorted(os.fsdecode(paths).split("\0")[:-1])
    for path in files:
        if Path(path).is_absolute() or ".." in Path(path).parts:
            raise ValueError("Use a repository-relative probe path")
        yield "probe", str(Path(path)), [str(Path(path))]


def planner(helper):
    # Each tree needs a fresh copy of the selector's in-process graph caches.
    spec = importlib.util.spec_from_file_location(
        "selector", HERE.parent / "test-plan.py"
    )
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    module.unit_helper = str(helper)
    return module


@contextlib.contextmanager
def snapshot(commit):
    # Archive committed files only. Neither working copy nor its dependencies are modified.
    with tempfile.TemporaryDirectory(prefix="selection-") as work:
        with subprocess.Popen(
            ["git", "archive", commit], stdout=subprocess.PIPE
        ) as archive:
            subprocess.run(["tar", "-x", "-C", work], stdin=archive.stdout, check=True)
            if archive.wait():
                raise RuntimeError("git archive failed")
        with contextlib.chdir(Path(work).resolve()):
            os.environ.pop("GOWORK", None)
            subprocess.run(["pnpm", "install", "--frozen-lockfile"], check=True)
            subprocess.run(
                [
                    "make",
                    "-s",
                    "-C",
                    "backend",
                    "composition",
                    "COMPOSITION_FLAGS=-include-development",
                ],
                check=True,
            )
            os.environ["GOWORK"] = str(Path.cwd() / "build/composition/go.work")
            yield


def inventory(module, folder):
    weights = {}
    # Use one timing table for both trees, including when a patch changes that table.
    for line in (
        (TOOLS / "scripts/integration-test-timing.txt").read_text().splitlines()
    ):
        if line.startswith("backend|"):
            root, pkg, name, value = line.split("|")
            weights[str(Path(root, pkg)), name] = float(value)
    default = statistics.median(v for (_, name), v in weights.items() if name == "*")
    costs, counts, sources = Counter(), Counter(), Counter()
    inventory = sorted(module.integration_inventory())
    if len(set(inventory)) != len(inventory):
        raise ValueError("Duplicate integration test in inventory")
    with (folder / "inventory.csv").open("w", newline="") as stream:
        writer = csv.writer(stream)
        writer.writerow(["package", "test", "weight", "source"])
        for pkg, name in inventory:
            source = (
                "test"
                if (pkg, name) in weights
                else "package" if (pkg, "*") in weights else "median"
            )
            value = weights.get((pkg, name), weights.get((pkg, "*"), default))
            costs[pkg] += value
            counts[pkg] += 1
            sources[source] += 1
            writer.writerow([pkg, name, value, source])
    print(
        f"{len(inventory)} integration tests, {len(costs)} packages, weights {dict(sources)}"
    )
    return costs, counts


def local_estimate(plan, mode, key):
    # Freeze all prices across trees. Never treat a newly introduced package as free.
    planning = REFERENCE["planning"][mode]
    overhead = planning.get(key[:10], statistics.median(planning.values()))
    if plan.fallback:
        return REFERENCE["full"] + overhead, 0, 0
    go = REFERENCE["go_seconds"]
    vitest = REFERENCE["vitest_ms"]
    packages = set(plan.targets.get("Go unit", {})) - plan.test_names.keys()
    files = plan.targets.get("Vitest", {})
    unknown_go, unknown_fe = packages - go.keys(), files.keys() - vitest.keys()
    typical_go = statistics.median(go.values())
    typical_fe = statistics.median(vitest.values())
    backend = REFERENCE["backend"]
    if not plan.full_backend:
        backend = max((go.get(p, typical_go) for p in packages - {GATES}), default=0)
        if GATES in packages:
            backend += go[GATES]
        backend += sum(REFERENCE["named"][p] for p in plan.test_names)
    frontend = REFERENCE["frontend"]
    if not plan.full_frontend:
        share = sum(vitest.get(f, typical_fe) for f in files) / sum(vitest.values())
        frontend = REFERENCE["vitest"] * share
    return backend + frontend + overhead, len(unknown_go), len(unknown_fe)


def scope(plan):
    if plan.fallback:
        return "full"
    if plan.full_backend:
        return "backend"
    return "frontend" if plan.full_frontend else "targeted"


def describe(plan):
    return dict(
        scope=scope(plan),
        reasons=plan.targets,
        named=plan.test_names,
        deferred=plan.deferred,
        omitted=plan.omitted,
        full=plan.fallback,
        backend=plan.full_backend,
        frontend=plan.full_frontend,
    )


def row(module, sample, key, paths, mode, costs, counts, details):
    local, db = (
        module.Plan(tagged, mode == "focus", mode == "smoke")
        for tagged in (False, True)
    )
    local.select(paths)
    db.select(paths)
    packages = (
        set(costs)
        if db.fallback or db.full_backend
        else set(db.targets.get("integration", {}))
    )
    if packages - costs.keys():
        raise ValueError("Selected integration package missing from inventory")
    estimate, missing_go, missing_fe = local_estimate(local, mode, key)
    weight = sum(costs[p] for p in sorted(packages))
    details.write(
        json.dumps(
            dict(
                sample=sample,
                key=key,
                mode=mode,
                paths=paths,
                local=describe(local),
                integration=describe(db),
            ),
            sort_keys=True,
        )
        + "\n"
    )
    return dict(
        sample=sample,
        key=key,
        mode=mode,
        inputs=len(paths),
        local=scope(local),
        seconds=round(estimate, 2),
        deferred=len(local.deferred),
        go_packages=(
            "all"
            if local.fallback or local.full_backend
            else len(local.targets.get("Go unit", {}))
        ),
        named_tests=sum(map(len, local.test_names.values())),
        vitest_files=(
            "all"
            if local.fallback or local.full_frontend
            else len(local.targets.get("Vitest", {}))
        ),
        missing_go=missing_go,
        missing_vitest=missing_fe,
        db=scope(db),
        db_packages=len(packages),
        db_tests=sum(counts[p] for p in packages),
        db_weight=round(weight, 3),
        db_percent=round(100 * weight / sum(costs.values()), 4),
    )


def write_csv(path, rows):
    with path.open("w", newline="") as stream:
        writer = csv.DictWriter(stream, fieldnames=rows[0].keys())
        writer.writeheader()
        writer.writerows(rows)


def module_paths(module, folder):
    """Report one shortest import path per feature module and integration suite."""
    importers, tests, dirs, _ = module.go_graph(True)
    rows = {}
    prefix = "backend/internal/modules/"
    for name, directory in sorted(dirs.items()):
        if not directory.startswith(prefix):
            continue
        feature = directory[len(prefix) :].split("/")[0]
        for binary, chain in module.reached(importers, name, tests):
            suite = dirs[tests[binary]]
            route = [dirs[p] for p in chain[:-1]]
            if route[-1] != suite:
                route.append(suite)
            key = suite, feature
            if key not in rows or len(route) < len(rows[key]):
                rows[key] = route
    write_csv(
        folder / "module-paths.csv",
        [
            dict(suite=suite, feature=feature, path=" -> ".join(rows[suite, feature]))
            for suite, feature in sorted(rows)
        ],
    )


def replay(commit, folder, helper, inputs):
    print(f"Measuring {folder.name} {commit}", flush=True)
    folder.mkdir()
    with snapshot(commit):
        module = planner(helper)
        costs, counts = inventory(module, folder)
        for sample, key, paths in inputs:
            if sample == "probe" and not Path(key).is_file():
                print(
                    f"Warning: {key} is missing in {commit}. Inspect the fallback.",
                    flush=True,
                )
        start = time.monotonic()
        module.go_graph(False)
        module_paths(module, folder)
        module.frontend_graph()
        print(f"Built dependency graphs in {time.monotonic() - start:.1f}s", flush=True)
        with gzip.open(folder / "plans.jsonl.gz", "wt", compresslevel=1) as details:
            rows = [
                row(module, sample, key, paths, mode, costs, counts, details)
                for sample, key, paths in inputs
                for mode in MODES
            ]
        write_csv(folder / "changes.csv", rows)
        return rows


def summary(label, rows):
    for sample in ("original", "fresh"):
        for mode in MODES:
            group = [r for r in rows if r["sample"] == sample and r["mode"] == mode]
            if not group:
                continue
            seconds = [r["seconds"] for r in group]
            mean = statistics.mean(seconds)
            scopes = Counter(r["local"] for r in group)
            yield dict(
                tree=label,
                sample=sample,
                mode=mode,
                n=len(group),
                mean_s=round(mean, 2),
                median_s=statistics.median(seconds),
                max_s=max(seconds),
                slowest=max(group, key=lambda r: r["seconds"])["key"],
                vs_full_pct=round(100 * (1 - mean / REFERENCE["full"]), 2),
                full=scopes["full"],
                backend=scopes["backend"],
                frontend=scopes["frontend"],
                deferred_inputs=sum(r["deferred"] for r in group),
                mean_db_weight=round(statistics.mean(r["db_weight"] for r in group), 3),
                mean_db_pct=round(statistics.mean(r["db_percent"] for r in group), 3),
            )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--base", required=True, help="Common ancestor of the proposed change"
    )
    parser.add_argument("--head", default="HEAD")
    parser.add_argument("--fresh", help="Tip for the fresh sample (defaults to base)")
    parser.add_argument(
        "--count", type=int, default=50, help="Maximum additional first-parent diffs"
    )
    parser.add_argument(
        "--file", action="append", default=[], help="Single-file probe, repeatable"
    )
    parser.add_argument("--out", type=Path, required=True, help="New results directory")
    args = parser.parse_args()
    if git("rev-parse", "--show-prefix"):
        parser.error("Run from the root of the repository under test")
    if args.count < 0:
        parser.error("--count must be nonnegative")
    base, head, fresh = map(revision, (args.base, args.head, args.fresh or args.base))
    inputs = list(cases(fresh, args.count, args.file))
    out = args.out.resolve()
    out.mkdir(parents=True)
    os.environ.pop("GOWORK", None)
    os.environ.update(
        GOFLAGS="-trimpath",
        UNCACHED_TEST_PKGS="./gates",
        SOLO_TEST_PKGS="./internal/compose",
    )
    metadata = dict(
        base=base,
        head=head,
        fresh=fresh,
        original=revision(ORIGINAL),
        count=args.count,
        runner=git("-C", str(TOOLS), "rev-parse", "HEAD"),
        probes=args.file,
        node=tool_version("node", "--version"),
        go=tool_version("go", "version"),
        pnpm=tool_version("pnpm", "--version"),
    )
    (out / "revisions.json").write_text(json.dumps(metadata, indent=2) + "\n")
    with tempfile.TemporaryDirectory() as temp:
        helper = Path(temp).resolve() / "changed-tests"
        subprocess.run(
            ["go", "build", "-o", helper, "./changed-tests"],
            cwd=TOOLS / "backend/tools",
            env={**os.environ, "GOWORK": "off"},
            check=True,
        )
        before = replay(base, out / "before", helper, inputs)
        after = replay(head, out / "after", helper, inputs)
    summaries = list(summary("before", before)) + list(summary("after", after))
    write_csv(out / "summary.csv", summaries)
    changes = []
    for a, b in zip(before, after, strict=True):
        change = {k: a[k] for k in ("sample", "key", "mode")}
        for k in (
            "seconds",
            "db_packages",
            "db_tests",
            "db_weight",
            "vitest_files",
            "deferred",
        ):
            change["before_" + k], change["after_" + k] = a[k], b[k]
        changes.append(change)
    write_csv(out / "paired.csv", changes)
    print((out / "summary.csv").read_text(), end="")


def tool_version(*args):
    return subprocess.check_output(args, text=True).strip()


if __name__ == "__main__":
    main()
