<!-- prose:plain -->
<!-- describes: backend/tools/test-select backend/tools/internal/testreach scripts/test-select-coverage.sh scripts/test-select-shadow.sh .github/workflows/test-select-map.yml -->
# Integration tests by what they ran

`backend/tools/test-select` picks the integration tests a diff needs. No job acts on the pick yet:
`test-select (advisory)` in `ci.yml` holds the lane's failed tests against it, so a pick can be judged first.

## The map

Each night `test-select-map.yml` runs each test file of the backend module as its own process. It uses the
lane's covered binaries (`scripts/test-select-coverage.sh`). `make test-select-map` joins the pods into a map.
For each test file, the map records the functions it ran. It records each function by package and name, not
by line. So a map from last night's `main` still fits a pull request opened today.

The map also holds which functions and `var` values name each type, constant and `var`, and what each
test binary links.

## The pick

The pick reads `git diff -U0` from the map's commit to the pull request, and the pull request's own code:

- a changed function takes the test files that ran it;
- a changed type, constant or `var` takes the test files that ran a function naming it, also through a
  `var` whose value names it;
- an embedded file, or its `//go:embed` line, counts as a change to the `var` it fills;
- a changed import counts as a change to every function of its file;
- start-up code takes every test file whose binary links the package, even when the diff removes it. That is
  an `init` function, a blank `var` or import, or a build line;
- a renamed or binary file counts as changed on every line;
- a changed test helper takes the tests that reach it, through `backend/tools/internal/testreach`;
- another file of a package takes that package's test files, and a file outside every package takes all;
- a migration, the lane's own scripts and workflows, a module file, or Go outside `backend/` takes all;
- a test file whose coverage run failed is always taken.

## What the advisory job checks

A miss is a failed test the pick would have skipped. A package that failed with no test named, such as one
stopped by its timeout, is a miss unless the pick took the whole lane. The job names each miss in its summary,
and keeps the pick for 30 days as the `test-select` artifact. A shard that left no list of failed tests is
named too.

The pick cannot see a code path no test ran on the map's commit. Nor can it see what a test finds by name at
run time. A file outside `backend/` that a test reads takes no test, and extension tests are outside the
map. The misses show which of these gaps matter.
