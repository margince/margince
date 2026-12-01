// Which changed files the render gate (fe-uat.mjs) holds to "a component has a
// story". It lives here rather than in the gate because the gate is a
// straight-line script — it talks to git and to a browser as it loads — so the
// rule could not be asserted where it was written, and a coverage rule nothing
// tests is one nobody can change safely.

import { stable } from "./stable.mjs";

// A test-only module by NAME. `.testkit.` sits beside `.test.`: a testkit holds
// the fixtures and fetch fakes a suite shares, and nothing ships it. Keyed on
// the name rather than on "imported only by tests", which would also excuse a
// real component whose only importer so far is its own test — the exact case
// this gate exists to catch. Naming a shipped component `x.testkit.tsx` to dodge
// the gate would have to be deliberate.
const TEST_ONLY_NAME = /\.(test|testkit|stories)\./;

// A test-only module by LOCATION. A `testing/` directory holds the harnesses a
// suite mounts (src/testing/shellharness.tsx renders the shell and exports
// the queries its tests ask it) — the same thing the names above describe, said
// by where the file sits, so a story for one would document nothing a reader
// ships. Only a whole path segment counts, so `src/screens/testingground.tsx`
// is still a component the gate asks for a story.
const TESTING_DIRECTORY = /(?:^|\/)testing\//;

// needsStory answers whether a changed repo-relative path is a shipped
// component — a renderable source file, not a test, testkit, story or harness.
export function needsStory(file) {
  if (!/\.[tj]sx$/.test(file)) return false;
  if (TEST_ONLY_NAME.test(file)) return false;
  return !TESTING_DIRECTORY.test(file);
}

export const ALL_STORIES_FLAG = "--all-stories";
// The pull request job's cap: a run that every story would take past its
// timeout keeps to the diff's own reach, and the daily job renders the rest.
export const DIFF_ONLY_FLAG = "--diff-only";

export function baseRefFor(env) {
  const ref = env.FE_UAT_BASE_REF ?? "origin/main";
  if (!/^[a-zA-Z0-9][a-zA-Z0-9._/-]*$/.test(ref)) {
    throw new Error("FE_UAT_BASE_REF must name a git ref");
  }
  return ref;
}

// Shared Storybook configuration reaches every story.
export const changesSharedConfig = (changed) =>
  changed.some((file) => file.startsWith("frontend/.storybook/"));

export function scopeFor(argv, changed = []) {
  if (argv.includes(ALL_STORIES_FLAG)) return "all";
  return changesSharedConfig(changed) && !argv.includes(DIFF_ONLY_FLAG)
    ? "all"
    : "diff";
}

export function storiesInScope(entries, scope, importPaths) {
  const stories = entries.filter((entry) => entry.type === "story");
  if (scope === "all") return stories;
  return stories.filter((entry) => importPaths.has(entry.importPath));
}

// A story file the fan-out reached that the run selects no story from. A
// fan-out that loses a file on the way to the render would otherwise pass.
export function unrenderedStoryFiles(fanOut, stories) {
  const selected = new Set(stories.map((entry) => entry.importPath));
  return [...new Set([...fanOut.values()].flat())]
    .filter((file) => !selected.has(`./${file.replace(/^frontend\//, "")}`))
    .sort(stable);
}

// A story file on disk that no story entry came from: the build dropped it.
export function unresolvedStoryFiles(importPaths, stories) {
  const registered = new Set(stories.map((entry) => entry.importPath));
  return [...importPaths].filter((path) => !registered.has(path));
}

export function uatVerdict({
  scope,
  results,
  unresolved,
  unrendered = [],
  missing,
  allowMissing,
}) {
  // An all-stories run that captured nothing read a broken index, not a clean tree.
  const emptyCensus = scope === "all" && results.length === 0;
  const pass =
    !emptyCensus &&
    results.every((result) => result.pass) &&
    unresolved.length === 0 &&
    unrendered.length === 0 &&
    (allowMissing || missing.length === 0);
  return { pass, emptyCensus };
}

export function changesSince(git, base, { includeDeleted = false } = {}) {
  const filter = includeDeleted ? " --no-renames" : " --diff-filter=d";
  return [
    ...new Set([
      ...git(`diff --name-only${filter} ${base}`).split("\n"),
      ...git("ls-files --others --exclude-standard").split("\n"),
    ]),
  ].filter(Boolean);
}
