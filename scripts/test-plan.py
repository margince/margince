"""Plan local tests from the worktree. Also supplies the Go test-input census."""

import argparse
from functools import cache
import json
import os
from collections import defaultdict, deque
from pathlib import Path
import shlex
import subprocess
import sys


def output(*args, cwd=None, stdin=None):
    return subprocess.check_output(args, cwd=cwd, input=stdin).decode(
        errors="surrogateescape"
    )


def changes(ref, census):
    base = output("git", "merge-base", ref, "HEAD").strip()
    paths = ["--", "*.go"] if census else ["--"]
    # Show the old side of a rename too. It has no edges in the current graph.
    diff = output("git", "diff", "--no-renames", "--name-only", "-z", base, *paths)
    extra = output("git", "ls-files", "--others", "--exclude-standard", "-z", *paths)
    return base, sorted(set((diff + extra).split("\0")) - {""})


def packages(integration):
    fields = "Dir,ImportPath,ForTest,Imports,TestImports,XTestImports,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,EmbedFiles,Match"
    tags = ["-tags=integration"] if integration else []
    body = output(
        "go",
        "list",
        "-deps",
        "-test",
        "-json=" + fields,
        *tags,
        "./...",
        "./tools/...",
        cwd="backend",
    )
    decoder = json.JSONDecoder()
    offset = 0
    while offset < len(body):
        if body[offset].isspace():
            offset += 1
            continue
        package, offset = decoder.raw_decode(body, offset)
        if not package.get("ForTest") and not package["ImportPath"].endswith(".test"):
            yield package


def reached(importers, start, tests, nearest=False):
    """One shortest path per test. A visited node also breaks import cycles."""
    queue = deque([(start,)])
    seen = {start}
    depth = None
    while queue:
        chain = queue.popleft()
        if depth is not None and len(chain) > depth:
            break
        node = chain[-1]
        if node in tests:
            yield node, chain
            if nearest:
                depth = len(chain)
        if depth is not None:
            continue
        for parent in sorted(importers.get(node, ())):
            if parent not in seen:
                seen.add(parent)
                queue.append(chain + (parent,))


@cache
def integration_inventory():
    # The parallel lane owns the build constraints and the test inventory.
    discovery = output(
        "bash",
        "-euo",
        "pipefail",
        "-c",
        "source scripts/lib-laneorder.sh; lane_discover /dev/null backend",
    )
    rows = []
    for line in discovery.splitlines():
        module, package, test = line.split("|")
        rows.append((str(Path(module, package)), test))
    if not rows:
        raise ValueError("integration discovery found no test packages")
    return rows


@cache
def go_graph(integration):
    importers = defaultdict(set)
    tests, dirs, files = {}, {}, {}
    tagged = {p for p, _ in integration_inventory()} if integration else None
    for package in packages(integration):
        name = package["ImportPath"]
        if not package.get("Dir"):
            continue
        directory = os.path.relpath(os.path.realpath(package["Dir"]))
        if directory.startswith("../"):
            continue
        dirs[name] = directory
        for dep in package.get("Imports", []):
            importers[dep].add(name)
        for key in ("GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles", "EmbedFiles"):
            for file in package.get(key, []):
                files[os.path.join(directory, file)] = name
        if not package.get("Match") or not (
            package.get("TestGoFiles") or package.get("XTestGoFiles")
        ):
            continue
        if integration and directory not in tagged:
            continue
        # A test import reaches its own binary, never the package's callers.
        binary = name + ".test"
        tests[binary] = name
        for dep in [
            name,
            *package.get("TestImports", []),
            *package.get("XTestImports", []),
        ]:
            importers[dep].add(binary)
    if not tests:
        raise ValueError("go list found no test packages")
    if integration:
        missing = tagged - {dirs[name] for name in tests.values()}
        if missing:
            raise ValueError(
                "integration packages missing from go list: "
                + ", ".join(sorted(missing))
            )
    return importers, tests, dirs, files


def census_packages(changed):
    if not changed:
        return
    importers, tests, dirs, _ = go_graph(False)
    changed_dirs = {os.path.dirname(path) for path in changed}
    selected = set()
    for name, directory in dirs.items():
        if directory in changed_dirs:
            selected.update(tests[node] for node, _ in reached(importers, name, tests))
    for name in sorted(selected):
        print(name)


HANDBOOK = "backend/internal/modules/knowledge/handbook/"


def select_go(plan, paths, integration, docs=()):
    importers, tests, dirs, files = go_graph(integration)
    lane = "integration" if integration else "Go unit"
    if docs:
        # External reads key the test cache on the whole docs tree.
        for path, name in files.items():
            if not path.endswith("_test.go") or name + ".test" not in tests:
                continue
            source = Path(path).read_bytes()
            if b"gatekit.DeclareInputs" in source and b"/docs" in source:
                for page in docs:
                    plan.add(lane, dirs[name], page, [path], "declared docs input")
    by_package = defaultdict(list)
    for path in paths:
        if path in files:
            name = files[path]
            start = name + ".test" if path.endswith("_test.go") else name
            by_package[start].append(path)
    for start, sources in by_package.items():
        for binary, chain in reached(importers, start, tests, plan.focus):
            owner = tests[binary]
            route = [dirs[name] for name in chain[:-1]]
            if not route or route[-1] != dirs[owner]:
                route.append(dirs[owner])
            for path in sources:
                plan.add(lane, dirs[owner], path, route)


@cache
def vitest_files():
    inventory = output(
        "pnpm", "exec", "vitest", "list", "--filesOnly", "--json", cwd="frontend"
    )
    tests = {os.path.relpath(item["file"]) for item in json.loads(inventory)}
    if not tests:
        raise ValueError("Vitest found no test files")
    return tests


@cache
def frontend_graph():
    helper = Path(__file__).resolve().parents[1] / "frontend/scripts/test-imports.ts"
    return json.loads(
        output("node", str(helper), stdin=json.dumps(sorted(vitest_files())).encode())
    )


def select_frontend(plan, paths, docs=()):
    tests = vitest_files()
    if plan.smoke:
        # Vitest also owns tests outside src, including tests of the build scripts.
        for test in sorted(tests.intersection(plan.full_frontend)):
            del plan.full_frontend[test]
            plan.add("Vitest", test, test, [test])
    if docs:
        # Handbook and reference tests open pages directly, outside the import graph.
        for test in sorted(tests):
            source = Path(test).read_bytes()
            if b"node:fs" in source and b"docs" in source:
                for page in docs:
                    plan.add("Vitest", test, page, [test], "possible docs reader")
    if not paths:
        return
    importers = frontend_graph()
    for path in paths:
        for test, chain in reached(importers, path, tests, plan.focus):
            plan.add("Vitest", test, path, chain)


@cache
def named_tests(inputs):
    command = [unit_helper] if unit_helper else ["go", "run", "./tools/changed-tests"]
    return json.loads(
        output(*command, "-root", "..", "-unit-files", *inputs, cwd="backend")
    )


unit_helper = None


def smoke_units(units, changed):
    # These are the packages Make runs separately because they dominate the suite.
    special = (
        os.environ.get("UNCACHED_TEST_PKGS", "")
        + " "
        + os.environ.get("SOLO_TEST_PKGS", "")
    )
    large = {Path("backend", pkg) for pkg in special.split()} & set(map(Path, units))
    sources = {
        Path(p) for p in changed if p.endswith(".go") and Path(p).parent in large
    }
    keep = {p.parent for p in sources}
    files = {
        p if p.name.endswith("_test.go") else p.with_name(p.stem + "_test.go")
        for p in sources
    }
    gates = Path("backend/gates")
    if gates in large and any(p.startswith("docs/") for p in changed):
        keep.add(gates)
        files.update(gates.glob("docs*_test.go"))
    inputs = sorted(str(p) for p in files if p.is_file())
    names = {}
    if inputs:
        names = named_tests(tuple(inputs))
    return names, {str(p) for p in large - keep}


def smoke_vitest(tests, changed):
    dirs = {os.path.dirname(p) for p in changed if p.startswith("frontend/")}
    local = {test for test in tests if os.path.dirname(test) in dirs}
    # Prefer the edited tests and the ones named for an edited source in each directory.
    stems = {os.path.splitext(p)[0] for p in changed}
    pairs = {
        t
        for t in local
        if t in changed
        or os.path.splitext(t)[0].removesuffix(".test").removesuffix(".spec") in stems
    }
    paired_dirs = {os.path.dirname(t) for t in pairs}
    chosen = pairs | {t for t in local if os.path.dirname(t) not in paired_dirs}
    chosen.update(
        t
        for t, reasons in tests.items()
        if any(r == "possible docs reader" for _, r, _ in reasons)
    )
    return set(tests) - chosen if chosen else set()


class Plan:
    def __init__(self, integration, focus=False, smoke=False):
        self.integration = integration
        self.focus = focus or smoke
        self.smoke = smoke
        self.test_names = {}
        self.omitted = {}
        self.deferred = {}
        self.targets = defaultdict(lambda: defaultdict(list))
        self.fallback = {}
        self.full_backend = {}
        self.full_frontend = {}
        self.matched = set()

    def add(self, lane, target, path, chain, reason=None):
        self.matched.add(path)
        reason = reason or ("direct" if len(chain) == 1 else "indirect")
        self.targets[lane][target].append((path, reason, " -> ".join(chain)))

    def classify(self, changed):
        go, frontend, docs = [], [], []
        for path in changed:
            if path.startswith(
                (
                    "backend/api/",
                    "backend/migrations/",
                    "backend/pkg/",
                    "extensions/",
                    "instance/",
                    "docs/reference/mcp-tool-roles/",
                )
            ) or path.endswith(".sql"):
                self.fallback[path] = "shared contract, storage or extension input"
            elif path.startswith("docs/"):
                docs.append(path)
                if path.startswith("docs/reference/ui-copy-style"):
                    self.full_frontend[path] = (
                        "copy rules are read by frontend source checks"
                    )
            elif (
                path.startswith("backend/")
                and path.endswith(".go")
                and "/testdata/" not in path
            ) or (path.startswith(HANDBOOK) and path.endswith(".md")):
                if Path(path).is_file():
                    go.append(path)
                else:
                    self.full_backend[path] = (
                        "removed or renamed; previous consumers may be missing"
                    )
            elif path.startswith("backend/internal/compose/aicert/"):
                self.full_backend[path] = (
                    "certification tests read these files at runtime"
                )
            elif path in ("pnpm-lock.yaml", "pnpm-workspace.yaml", "package.json"):
                self.full_frontend[path] = "frontend dependencies changed"
            elif path == "frontend/src/mcp-apps/forbidden.json":
                self.fallback[path] = "the frontend and Go both use this vocabulary"
            elif path.startswith("frontend/"):
                if not Path(path).is_file():
                    self.full_frontend[path] = (
                        "removed or renamed; previous consumers may be missing"
                    )
                elif (
                    path.startswith("frontend/src/")
                    and path.endswith((".ts", ".tsx"))
                    and not path.endswith(".d.ts")
                    and "/testdata/" not in path
                ):
                    frontend.append(path)
                else:
                    self.full_frontend[path] = (
                        "frontend input outside the TypeScript import graph"
                    )
            elif path.startswith("scripts/") or Path(path).name == "Makefile":
                self.fallback[path] = (
                    "build and test tooling can change which checks run"
                )
            else:
                self.fallback[path] = (
                    "shared or unclassified input outside the import graphs"
                )
        return go, frontend, docs

    def select(self, changed):
        go, frontend, docs = self.classify(changed)
        if self.fallback and not self.focus:
            self.fallback.update(self.full_backend)
            self.fallback.update(self.full_frontend)
            return
        if docs:
            for path in docs:
                self.add(
                    "Go unit",
                    "backend/gates",
                    path,
                    ["backend/gates"],
                    "documentation gates",
                )
        declared_docs = () if self.focus else docs
        if (self.focus or not self.full_backend) and (go or declared_docs):
            select_go(self, go, False, declared_docs)
            if self.integration and go:
                select_go(self, go, True)
            for path in sorted(set(go) - self.matched):
                self.full_backend[path] = "no reachable Go test in the requested lanes"
        edited_tests = self.smoke and any(
            ".test." in p or ".spec." in p for p in self.full_frontend
        )
        if (self.focus or not self.full_frontend) and (
            frontend or docs or edited_tests
        ):
            select_frontend(self, frontend, docs)
            for path in sorted(set(frontend) - self.matched):
                self.full_frontend[path] = "no reachable Vitest file"
        if self.focus and self.targets:
            for causes in (self.fallback, self.full_backend, self.full_frontend):
                self.deferred.update(causes)
                causes.clear()
            if self.smoke:
                self.narrow(changed)
            return
        if self.full_backend:
            self.targets.pop("Go unit", None)
            self.targets.pop("integration", None)
        if self.full_frontend:
            self.targets.pop("Vitest", None)
        if self.fallback or (self.full_backend and self.full_frontend):
            self.fallback.update(self.full_backend)
            self.fallback.update(self.full_frontend)

    def narrow(self, changed):
        self.test_names, skip = smoke_units(self.targets.get("Go unit", {}), changed)
        if len(skip) == len(self.targets.get("Go unit", {})):
            skip.clear()
        skipped_files = smoke_vitest(self.targets.get("Vitest", {}), changed)
        for lane, omitted in (("Go unit", skip), ("Vitest", skipped_files)):
            if omitted:
                self.omitted[lane] = len(omitted)
                for target in omitted:
                    del self.targets[lane][target]
        kept = {
            p
            for targets in self.targets.values()
            for reasons in targets.values()
            for p, _, _ in reasons
        }
        for path in sorted(self.matched - kept):
            self.deferred[path] = "only reached tests outside the smoke pass"

    def report(self, base, changed):
        if base:
            print(
                f"Test plan from {base[:12]} to worktree ({len(changed)} changed files)"
            )
        else:
            print(f"Single-file preview for {changed[0]} (ignores the worktree diff)")
        if self.focus and changed:
            if self.targets:
                if self.smoke:
                    print("Partial smoke pass. Run without FOCUS for wider coverage.")
                    print(
                        "Gates and compose use changed tests, sibling tests and their callers."
                    )
                    print("Docs changes also select tests from gates/docs*_test.go.")
                    print(
                        "Vitest prefers changed tests and tests next to changed files."
                    )
                    for lane, count in self.omitted.items():
                        print(
                            f"  {lane} targets omitted from the focused plan: {count}"
                        )
                else:
                    print(
                        "Partial first pass. Only the nearest tests per input and lane run."
                    )
                    print(
                        "Go counts imports to the test binary, including its own package."
                    )
                    print(
                        "Docs use gates and Vitest readers. Run without FOCUS=1 for wider coverage."
                    )
                if self.deferred:
                    print(f"{len(self.deferred)} changed files deferred.")
                for path, reason in self.deferred.items():
                    print(f"  Deferred  {path}  {reason}")
            else:
                print("No focused targets. Using the standard fallback.")
        print(
            "Integration enabled"
            if self.integration
            else "Database tests excluded. Add INTEGRATION=1 to include them."
        )
        if not changed:
            print("No changes. Nothing to run.")
        elif self.fallback:
            print("Full fallback. Imports alone cannot identify the affected tests.")
            for path in changed:
                print(f"  {path}  {self.fallback.get(path, 'covered by full run')}")
        else:
            for scope, causes in (
                ("backend", self.full_backend),
                ("frontend", self.full_frontend),
            ):
                if causes:
                    print(f"Full {scope} tests")
                    for path, reason in causes.items():
                        print(f"  {path}  {reason}")
            if self.targets:
                print("Each arrow points from a dependency to its importer.")
            for lane, targets in self.targets.items():
                direct = sum(
                    any(reason != "indirect" for _, reason, _ in reasons)
                    for reasons in targets.values()
                )
                count = len(targets)
                label = "target" if count == 1 else "targets"
                print(
                    f"\n{lane} ({count} {label}, {direct} direct, {count - direct} indirect)"
                )
                for target, reasons in sorted(targets.items()):
                    print(f"  {target}")
                    if lane == "Go unit" and target in self.test_names:
                        print(
                            f"    {len(self.test_names[target])} named tests in the -run filter below"
                        )
                    for path, reason, route in sorted(reasons):
                        print(f"    {reason}  {path}")
                        if reason == "indirect" or reason == "declared docs input":
                            print(f"      {route}")

    def commands(self):
        if self.fallback:
            yield ".", ["make", "check-all" if self.integration else "check"]
            return
        if self.full_backend:
            yield "backend", ["make", "test", "test-extensions", "COMPOSITION_READY=1"]
        units = sorted(set(self.targets.get("Go unit", {})) - self.test_names.keys())
        uncached = os.environ.get("UNCACHED_TEST_PKGS", "").split()
        for package, names in sorted(self.test_names.items()):
            rel = "./" + os.path.relpath(package, "backend")
            cmd = ["../scripts/with-tree-digests.sh", "go", "test"]
            if rel in uncached:
                cmd = [
                    "env",
                    "CHECK_BASE_REF=" + os.environ["PLAN_BASE"],
                    "GOMEMLIMIT=" + os.environ["GATES_GOMEMLIMIT"],
                    "go",
                    "test",
                    "-count=1",
                    "-timeout",
                    "25m",
                ]
            yield "backend", [*cmd, "-run", "^(" + "|".join(names) + ")$", rel]
        cached = [
            p for p in units if "./" + os.path.relpath(p, "backend") not in uncached
        ]
        if cached:
            yield "backend", [
                "../scripts/with-tree-digests.sh",
                "go",
                "test",
                *["./" + os.path.relpath(p, "backend") for p in cached],
            ]
        if len(cached) < len(units):
            yield "backend", ["make", "test-uncached", "COMPOSITION_READY=1"]
        if self.full_frontend:
            yield ".", [
                "make",
                "fe-drift",
                "fe-unit",
                "fe-census",
                "fe-test-ext",
                "COMPOSITION_READY=1",
            ]
        if "Vitest" in self.targets:
            tests = sorted(
                os.path.relpath(p, "frontend") for p in self.targets["Vitest"]
            )
            yield "frontend", ["pnpm", "exec", "vitest", "run", *tests]
        if self.integration and self.full_backend:
            yield "backend", ["make", "test-integration", "COMPOSITION_READY=1"]
        for directory in sorted(self.targets.get("integration", {})):
            yield "backend", [
                "make",
                "test-it",
                "COMPOSITION_READY=1",
                "DIR=" + directory,
            ]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("base")
    parser.add_argument("--census", action="store_true")
    parser.add_argument("--run", action="store_true")
    parser.add_argument("--integration", action="store_true")
    parser.add_argument("--focus", action="store_true")
    parser.add_argument("--smoke", action="store_true")
    args = parser.parse_args()
    os.chdir(output("git", "rev-parse", "--show-toplevel").strip())
    preview = os.environ.get("FILE") if not args.census else None
    if preview:
        if args.run:
            parser.error(
                "FILE is only for test-plan. Remove it to run the worktree diff."
            )
        file = Path(preview)
        if file.is_absolute() or ".." in file.parts or not file.is_file():
            parser.error(
                "FILE must name an existing file relative to the repository root"
            )
        base, changed = None, [str(file)]
    else:
        base, changed = changes(args.base, args.census)
    if args.census:
        census_packages(changed)
        return
    plan = Plan(args.integration, args.focus, args.smoke)
    plan.select(changed)
    plan.report(base, changed)
    commands = list(plan.commands())
    for cwd, cmd in commands:
        print(f"\n[{cwd}] {shlex.join(cmd)}", flush=True)
    if args.run:
        for cwd, cmd in commands:
            subprocess.run(cmd, cwd=cwd, check=True)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        sys.exit(f"test plan failed: {error}")
