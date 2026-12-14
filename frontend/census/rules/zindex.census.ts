// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Stacking has one ladder, the `--z-*` rungs in tokens.css. A layer inside one
// component counts -1 to 3 on its own. A number above that bids against another
// component's layer, and two bids made in two files never see each other.

import { join } from "node:path";
import type { CensusFile, CensusRule } from "../tree";
import { srcDir } from "../tree";
import { scannableSource } from "./conformance.census";

const tokensFile = join(srcDir, "design-system", "tokens.css");

/** The rungs, as tokens.css declares them. */
export function rungs(tokens: string): Set<string> {
  return new Set([...tokens.matchAll(/(--z-[a-z-]+)\s*:/g)].map((m) => m[1]));
}

const LOCAL = /^-?[0-3]$/;

/** True where a stacking value stays inside its component or names a rung. */
export function onTheLadder(
  value: string,
  ladder: ReadonlySet<string>,
): boolean {
  const v = value.trim();
  if (v === "auto" || v === "inherit" || LOCAL.test(v)) return true;
  const named = [...v.matchAll(/var\((--z-[a-z-]+)\)/g)].map((m) => m[1]);
  if (named.length === 0 || !named.every((name) => ladder.has(name))) {
    return false;
  }
  // A calc() may step past a rung by a local count, never bid its own number.
  return (
    v
      .replace(/var\(--z-[a-z-]+\)/g, "")
      .match(/\d+/g)
      ?.every((n) => Number(n) <= 3) ?? true
  );
}

/** Each stacking value in a file that is off the ladder, with its line. */
export function offLadder(
  file: Pick<CensusFile, "rel" | "text">,
  ladder: ReadonlySet<string>,
): string[] {
  const text = scannableSource(file.rel, file.text);
  const property = file.rel.endsWith(".css")
    ? /z-index\s*:\s*([^;}]+)/g
    : /zIndex\s*:\s*["'`]?([^,}"'`\n]+)/g;
  return [...text.matchAll(property)]
    .filter((m) => !onTheLadder(m[1], ladder))
    .map(
      (m) =>
        `${file.rel}:${text.slice(0, m.index).split("\n").length}  stacks at ${m[1].trim()}, not a --z-* rung`,
    );
}

export const rule: CensusRule = {
  name: "zindex",
  corpus: (tree) =>
    tree.files.filter(
      (file) =>
        (file.area === "src" || file.area === "extensions") &&
        /\.(css|tsx?)$/.test(file.rel) &&
        !/\.(test|stories)\.tsx?$/.test(file.rel) &&
        !file.rel.endsWith(".d.ts") &&
        file.path !== tokensFile,
    ),
  floors: (corpus, tree) => [
    ...(corpus.filter((file) => file.rel.endsWith(".css")).length > 100
      ? []
      : ["fewer than 100 stylesheets were read"]),
    ...(rungs(tree.at(tokensFile)?.text ?? "").size > 5
      ? []
      : ["design-system/tokens.css was not read with its --z-* ladder"]),
  ],
  across: (corpus, tree) => {
    const ladder = rungs(tree.at(tokensFile)?.text ?? "");
    return corpus.flatMap((file) => offLadder(file, ladder));
  },
  advice:
    "A layer that must clear another component's names a --z-* rung from design-system/tokens.css; " +
    "-1 to 3 stay for a stack inside one component. A layer no rung fits adds a rung there, in " +
    "its place in the order and with its job, never a number in the stylesheet.",
};
