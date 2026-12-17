// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Motion reads the ladder in tokens.css: a duration is a `--dur-*` rung and a
// curve an `--ease-*` one. A literal is a step nobody chose. The ledger pins
// each file's count of the literals it still holds, and a count only falls.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  baseFindings,
  baseLedger,
  baseWithRenames,
  type LedgerWords,
  ledgerFindings,
  readLedger,
  type Site,
} from "../ledger";
import {
  type CensusFile,
  type CensusRule,
  frontendRoot,
  srcDir,
} from "../tree";
import { scannableSource } from "./conformance.census";
import { pinnedCountFindings } from "./pinned-count";

export const LEDGER_FILE = "census/motion-ledger.txt";

// The sum of the ledger's counts. It may only fall: a file that reads the
// ladder lowers its line and this number in the same change. Last: brief.feed.css.
export const MOTION_LITERALS = 59;

const LEDGER_WORDS: LedgerWords = {
  file: LEDGER_FILE,
  pin: "MOTION_LITERALS in motion.census.ts",
  noun: "motion literals",
  cleared: "it reads the ladder",
  fix: "read a rung",
};

const tokensFile = join(srcDir, "design-system", "tokens.css");

const DECLARATION =
  /(^|[;{\s])((?:transition|animation)(?:-duration|-delay|-timing-function)?|--[\w-]+)\s*:\s*([^;{}]+)/i;
const TIME = /(?<![\w.-])(-?(?:\d*\.)?\d+(?:e[+-]?\d+)?)m?s\b/gi;
const KEYWORD_CURVE = /(?<![\w-])(ease(?:-in-out|-in|-out)?)(?![\w-])/gi;
const WRITTEN_CURVE = /cubic-bezier\([^)]*\)/gi;

/** The value with quoted strings and `var()` names blanked: `"ease"` and `var(--ease-out)` name no keyword. */
const withoutVarNames = (value: string) =>
  value.replace(/"[^"]*"|'[^']*'|var\(\s*--[\w-]+/gi, (span) =>
    " ".repeat(span.length),
  );

/** The values in one declaration that step off the ladder, each once. */
export function offLadder(value: string): string[] {
  const named = withoutVarNames(value);
  const curves = named.match(WRITTEN_CURVE) ?? [];
  const keywords = [...named.matchAll(KEYWORD_CURVE)].map((m) => m[1]);
  const times = [...named.matchAll(TIME)]
    .filter((m) => Number(m[1]) !== 0)
    .map((m) => m[0]);
  return [...new Set([...curves, ...keywords, ...times])];
}

/** Each declaration in a stylesheet that steps off the motion ladder. */
export function sheetStrays(rel: string, text: string): Site[] {
  const active = scannableSource(rel, text);
  const out: Site[] = [];
  const declarations = new RegExp(DECLARATION.source, `${DECLARATION.flags}g`);
  for (let m = declarations.exec(active); m; m = declarations.exec(active)) {
    const reasons = offLadder(m[3]);
    if (reasons.length > 0) {
      const at = m.index + m[1].length;
      out.push({
        line: active.slice(0, at).split("\n").length,
        what: `\`${m[2]}\` writes ${reasons.join(", ")} where a rung belongs`,
      });
    }
  }
  return out;
}

/** Each line of a module that writes its own curve, for a style or the Web Animations API. */
export function moduleStrays(rel: string, text: string): Site[] {
  return scannableSource(rel, text)
    .split("\n")
    .flatMap((line, at) =>
      /cubic-bezier\(/i.test(line)
        ? [{ line: at + 1, what: "a curve written out, not an --ease-* rung" }]
        : [],
    );
}

const shipped = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  file.path !== tokensFile &&
  !/\.(test|stories)\.tsx?$/.test(file.rel) &&
  /\.(css|tsx?)$/.test(file.rel) &&
  !file.rel.endsWith(".d.ts");

const stray = (file: CensusFile) =>
  file.rel.endsWith(".css")
    ? sheetStrays(file.rel, file.text)
    : moduleStrays(file.rel, file.text);

export const rule: CensusRule = {
  name: "motion",
  corpus: (tree) => tree.files.filter(shipped),
  floors: (corpus, tree) => [
    ...(corpus.filter((file) => file.rel.endsWith(".css")).length > 100
      ? []
      : ["fewer than 100 stylesheets were read"]),
    ...(tree.at(tokensFile)?.text.includes("--dur-state")
      ? []
      : ["design-system/tokens.css was not read with its --dur-* ladder"]),
  ],
  across: (corpus) => {
    const sites = new Map<string, Site[]>();
    for (const file of corpus) {
      const found = stray(file);
      if (found.length > 0) sites.set(file.rel, found);
    }
    const ledger = readLedger(
      readFileSync(join(frontendRoot, LEDGER_FILE), "utf8"),
      LEDGER_FILE,
    );
    const { base, renames } = baseWithRenames(
      baseLedger("motion", LEDGER_FILE),
    );
    return [
      ...ledger.problems,
      ...baseFindings(ledger.counts, base, renames, LEDGER_WORDS),
      ...ledgerFindings(
        sites,
        ledger.counts,
        new Set(corpus.map((file) => file.rel)),
        MOTION_LITERALS,
        LEDGER_WORDS,
      ),
      ...pinnedCountFindings(
        "census/rules/motion.census.ts",
        "MOTION_LITERALS",
      ),
    ];
  },
  advice:
    "A duration is var(--dur-*) and a curve var(--ease-*), from design-system/tokens.css; " +
    "`linear` and `steps()` are not curves to choose and pass. Pick the rung whose role the " +
    "motion has. A motion no rung fits adds a rung there, with its role, never a local value. " +
    "A file whose count fell lowers its line in census/motion-ledger.txt and MOTION_LITERALS; " +
    "never add a line or raise a count.",
};
