// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The shell asks Filters and views questions (which page an address opens,
// whether it heads itself) without drawing any of it. `filtersaddress.ts` and
// `savedviews.queries.ts` are the light halves that answer; the filter pages,
// the builder and the library load in their own chunk.
//
// The split holds only transitively, so this walks the import graph and fails
// on what is reachable, naming the path.

import { basename, join, relative } from "node:path";
import { SCREEN_ROOTS } from "../../src/testing/screenfiles";
import { importTrail, productionModules, trailsFrom } from "../imports";
import { type CensusFile, type CensusRule, srcDir } from "../tree";

const NOUNS = "(filter|listlibrary|savedviews|viewactions)";
const STARTS_WITH_NOUN = new RegExp(`^${NOUNS}`);
const NAMES_A_NOUN = new RegExp(`(^|[./_-])${NOUNS}`);

/** Pages naming a noun past the start of their name, owned by another screen. */
const ELSEWHERE = new Set([
  "src/features/ai/aicalls-filters.tsx",
  "src/features/analytics/reporting.filters.tsx",
]);

const pagesOf = (files: readonly CensusFile[]) =>
  productionModules(files, SCREEN_ROOTS).filter((file) =>
    file.path.endsWith(".tsx"),
  );

// The filter UI modules, derived from the names that spell them.
const targetsOf = (pages: readonly CensusFile[]) =>
  new Set(
    pages
      .filter((file) => STARTS_WITH_NOUN.test(basename(file.path)))
      .map((file) => file.path),
  );

const listsDir = join(srcDir, "features", "lists");

// The settings pages load in their own chunk, so they may draw a filter page.
const LAZY_SETTINGS = "src/app/settings/";

const LIGHT_MODULES = [
  join(srcDir, "lib", "filtersaddress.ts"),
  join(listsDir, "savedviews.queries.ts"),
];

export const rule: CensusRule = {
  name: "filters-imports",
  corpus: (tree) =>
    productionModules(tree.files, ["app", "lib", ...SCREEN_ROOTS]),
  // A gate that read a smaller tree would still pass, so it has to see the
  // pages it guards and an edge between them.
  floors: (corpus, tree) => {
    const targets = [...targetsOf(pagesOf(corpus))];
    const trail = importTrail(
      tree,
      [join(listsDir, "filters.tsx")],
      new Set([join(listsDir, "filterbuilder.tsx")]),
    );
    const present = new Set(tree.files.map((file) => file.path));
    return [
      ...LIGHT_MODULES.filter((path) => !present.has(path)).map(
        (path) =>
          `light module ${relative(join(srcDir, ".."), path)} is not in the tree`,
      ),
      ...["filters.tsx", "filterbuilder.tsx"]
        .filter((name) => !targets.includes(join(listsDir, name)))
        .map((name) => `src/features/lists/${name} is not a guarded page`),
      ...(trail === null
        ? ["no import path from filters.tsx to filterbuilder.tsx was found"]
        : []),
    ];
  },
  across: (corpus, tree) => {
    const pages = pagesOf(corpus);
    const targets = targetsOf(pages);
    const shell = productionModules(corpus, ["app", "lib"])
      .filter((file) => !file.rel.startsWith(LAZY_SETTINGS))
      .map((file) => file.path);
    const reach = trailsFrom(tree, [...shell, ...LIGHT_MODULES], targets).map(
      (trail) => `reaches a filter page: ${trail.join(" -> ")}`,
    );
    // A name the prefix misses, such as `list-filter.tsx`, leaves its page unguarded.
    const named = pages.filter((file) =>
      NAMES_A_NOUN.test(basename(file.path)),
    );
    const unguarded = named
      .filter((file) => !targets.has(file.path) && !ELSEWHERE.has(file.rel))
      .map((file) => `${file.rel}: names a filter noun but is not guarded`);
    const stale = [...ELSEWHERE]
      .filter((rel) => !named.some((file) => file.rel === rel))
      .map(
        (rel) => `${rel}: listed in ELSEWHERE but no such page names a noun`,
      );
    return [...reach, ...unguarded, ...stale];
  },
  advice:
    "The shell (src/app, src/lib) and the light modules src/lib/filtersaddress.ts " +
    "and src/features/lists/savedviews.queries.ts must not reach a filter page, " +
    "or the pages load with the shell. Cut the edge the path names. A light " +
    "module that moved is renamed in LIGHT_MODULES.",
};
