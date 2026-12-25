// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Every line icon comes from design-system/icons, by name. Lucide drew them
// before, and one icon of another set beside these reads as a mistake.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { type CensusFile, type CensusRule, srcDir } from "../tree";

const ICONS = join(srcDir, "design-system", "icons");
const NAMES = join(ICONS, "names.json");

/**
 * The glyphs a unit names for its entries. backend/pkg/extension promises them
 * by their Lucide names and drawings, so they stay until that surface changes.
 */
export const PROMISED = join(srcDir, "components", "extensionentries.tsx");

// Raw text: a `require`, an `import()`, an `.mdx` page or a path into
// node_modules names the package where no import statement shows.
const LUCIDE = /lucide-(?:react|static)|["'`/]lucide["'`/]/g;
// The build picks each drawing out of the index; the index is the one door.
const PAST_THE_INDEX = /icons\/(?:glyphs|pixilui|drawn)\//g;

export const CORPUS_FILE = /\.(ts|tsx|mts|cts|js|jsx|mjs|cjs|mdx|css|html)$/;

const linesOf = (text: string, pattern: RegExp) =>
  [...text.matchAll(pattern)].map(
    (match) => text.slice(0, match.index).split("\n").length,
  );

export function strayIconLines(path: string, text: string): number[] {
  if (path.startsWith(ICONS)) return [];
  return [
    ...(path === PROMISED ? [] : linesOf(text, LUCIDE)),
    ...linesOf(text, PAST_THE_INDEX),
  ];
}

/** Names that would draw the AI mark a second time, or a company's logo. */
export function foreignNames(
  names: Readonly<Record<string, string>>,
): string[] {
  return Object.entries(names)
    .filter(
      ([name, file]) =>
        /^(?:Sparkles?|Stars?)$/.test(name) ||
        /^(?:ai|brand)(?:-|$)/.test(file),
    )
    .map(([name, file]) => `${name}: ${file}`);
}

const isCorpus = (file: CensusFile) =>
  (file.area === "src" ||
    file.area === "extensions" ||
    file.rel === "index.html") &&
  CORPUS_FILE.test(file.path);

export const rule: CensusRule = {
  name: "lineicons",
  corpus: (tree) => tree.files.filter(isCorpus),
  floors: (corpus) => [
    ...(corpus.length > 100 ? [] : ["100 or fewer files were read"]),
    ...(corpus.filter((file) => /\/icons";/.test(file.text)).length > 100
      ? []
      : ["100 or fewer files import design-system/icons"]),
    ...(linesOf(
      corpus.find((file) => file.path === PROMISED)?.text ?? "",
      LUCIDE,
    ).length > 0
      ? []
      : [
          "extensionentries.tsx imports no Lucide glyph; drop it from this rule and lucide-react from package.json",
        ]),
  ],
  across: (corpus) => [
    ...corpus.flatMap((file) =>
      strayIconLines(file.path, file.text).map((line) => `${file.rel}:${line}`),
    ),
    ...foreignNames(JSON.parse(readFileSync(NAMES, "utf8"))).map(
      (name) => `src/design-system/icons/names.json: ${name}`,
    ),
  ],
  advice:
    "Import the icon by name from src/design-system/icons; the README there under " +
    "Line icons says how to add one. The AI mark is SparksMark, and a company's " +
    "logo is ProviderMark.",
};
