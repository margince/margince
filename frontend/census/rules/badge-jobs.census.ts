// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A `<Badge>` that names no `job` draws the plain soft pill. The ledger pins
// each module's count of them, and a count only falls.
// Not counted: the views' `badge()` builder (src/mcp-apps/badge.ts), which takes
// no job, and a Badge reached through `const Pill = Badge`, createElement or `as={Badge}`.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { mayHoldLiteral } from "../../scripts/lib/literal-text";
import { type CensusFile, type CensusRule, frontendRoot, git } from "../tree";
import { badgeNames, isBadgeTag, uncast } from "./badge-spelling.census";
import { type BaseText, baseText } from "./story-play-waivers";

export const LEDGER_FILE = "census/badge-jobless-waivers.txt";

/**
 * A `job` attribute, whatever its value, or a `job` in a literal spread. A
 * spread the census cannot read, `{...props}`, names none.
 */
function namesJob(attributes: ts.JsxAttributes): boolean {
  return attributes.properties.some((property) => {
    if (ts.isJsxAttribute(property)) {
      return property.name.getText() === "job";
    }
    const spread = uncast(property.expression);
    return (
      ts.isObjectLiteralExpression(spread) &&
      spread.properties.some((member) => member.name?.getText() === "job")
    );
  });
}

export type BadgeSites = Readonly<{ elements: number; jobless: number[] }>;

/** Every `<Badge>` element in a module, and the line of each that names no job. */
export function badgeSites(source: ts.SourceFile): BadgeSites {
  const names = badgeNames(source);
  const jobless: number[] = [];
  let elements = 0;
  const visit = (node: ts.Node): void => {
    if (
      (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) &&
      isBadgeTag(node.tagName, names)
    ) {
      elements++;
      if (!namesJob(node.attributes)) {
        const at = source.getLineAndCharacterOfPosition(node.getStart(source));
        jobless.push(at.line + 1);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return { elements, jobless };
}

export type Ledger = Readonly<{
  counts: ReadonlyMap<string, number>;
  /** Each line that is not `<path> <count>`, as the finding to print. */
  problems: readonly string[];
}>;

const LEDGER_LINE = /^(\S+) ([1-9]\d*)$/;

/** The pinned count of each module, from lines of `<path from frontend/> <count>`. */
export function readLedger(text: string): Ledger {
  const counts = new Map<string, number>();
  const problems: string[] = [];
  text.split("\n").forEach((line, at) => {
    const trimmed = line.trim();
    if (trimmed === "" || trimmed.startsWith("#")) return;
    const parsed = LEDGER_LINE.exec(trimmed);
    const where = `${LEDGER_FILE}:${at + 1}`;
    if (!parsed?.[1] || !parsed[2]) {
      problems.push(
        `${where} is not \`<path> <count above zero>\`: ${trimmed}`,
      );
    } else if (counts.has(parsed[1])) {
      problems.push(`${where} lists ${parsed[1]} a second time`);
    } else {
      counts.set(parsed[1], Number(parsed[2]));
    }
  });
  return { counts, problems };
}

// The sum of the ledger's counts. It may only fall: a module that names its
// jobs lowers its line and this number in the same change.
export const JOBLESS_BADGES = 541;

// More sites than a module's pin fail, even when another module lost one.
// Fewer ask for the pin to come down, so the slack cannot be spent again.
export function ledgerFindings(
  jobless: ReadonlyMap<string, readonly number[]>,
  ledger: ReadonlyMap<string, number>,
  read: ReadonlySet<string>,
  pinned = JOBLESS_BADGES,
): string[] {
  const out: string[] = [];
  for (const [path, lines] of jobless) {
    const kept = ledger.get(path) ?? 0;
    if (lines.length > kept) {
      out.push(
        ...lines.map(
          (line) =>
            `${path}:${line}  <Badge> names no job; the ledger keeps ${kept} here`,
        ),
      );
    } else if (lines.length < kept) {
      out.push(`${path}: lower its count in ${LEDGER_FILE} to ${lines.length}`);
    }
  }
  for (const path of ledger.keys()) {
    if (!read.has(path)) {
      out.push(
        `${path}: delete its line in ${LEDGER_FILE}, no such module is read`,
      );
    } else if (!jobless.has(path)) {
      out.push(
        `${path}: delete its line in ${LEDGER_FILE}, it names every job`,
      );
    }
  }
  const total = [...ledger.values()].reduce((sum, count) => sum + count, 0);
  if (total > pinned) {
    out.push(
      `${LEDGER_FILE} keeps ${total} jobless badges and the pin is ${pinned}; the ledger only falls, so name the job instead`,
    );
  } else if (total < pinned) {
    out.push(
      `${LEDGER_FILE} keeps ${total} jobless badges; lower JOBLESS_BADGES in badge-jobs.census.ts to ${total}`,
    );
  }
  return out;
}

/** The ledger at the base; a skipped or absent base is said once, as a notice. */
export function baseLedger(
  env: NodeJS.ProcessEnv = process.env,
  run: typeof git = git,
): BaseText {
  const base = baseText(`frontend/${LEDGER_FILE}`, env, run);
  if (base.kind === "skipped") {
    console.warn(`badge-jobs: ${base.notice}`);
  } else if (base.kind === "absent") {
    console.warn(
      `badge-jobs: ${LEDGER_FILE} is new at ${base.at}, so its lines are not held against a base`,
    );
  }
  return base;
}

/**
 * Each new line's pin, taken from a line whose module is gone, as a move leaves
 * it. The largest gone line goes to the largest new one, and each funds one.
 */
function movedFrom(
  ledger: ReadonlyMap<string, number>,
  before: ReadonlyMap<string, number>,
  read: ReadonlySet<string>,
): Map<string, number> {
  const gone = [...before]
    .filter(([path]) => !ledger.has(path) && !read.has(path))
    .map(([, count]) => count)
    .sort((a, b) => b - a);
  const arrived = [...ledger]
    .filter(([path]) => !before.has(path))
    .sort(([, a], [, b]) => b - a);
  const moves = new Map<string, number>();
  for (const [path, count] of arrived) {
    const at = gone.findIndex((carried) => carried >= count);
    if (at >= 0) {
      moves.set(path, gone[at] ?? count);
      gone.splice(at, 1);
    }
  }
  return moves;
}

// A hand edit could raise one module's line and lower another's at the same
// total. So each line is held against the same ledger at the base.
export function baseFindings(
  ledger: ReadonlyMap<string, number>,
  base: BaseText,
  read: ReadonlySet<string>,
): string[] {
  if (base.kind === "unread") {
    return [
      `${LEDGER_FILE}: ${base.why}, so the ledger cannot be checked against its base`,
    ];
  }
  if (base.kind !== "text") return [];
  const before = readLedger(base.text).counts;
  const moves = movedFrom(ledger, before, read);
  return [...ledger].flatMap(([path, count]) => {
    const was = before.get(path) ?? moves.get(path);
    if (was === undefined) {
      return [
        `${LEDGER_FILE}: ${path} is not in the ledger at ${base.at}; the ledger only falls, so name the job instead`,
      ];
    }
    return count > was
      ? [
          `${LEDGER_FILE}: ${path} keeps ${count}, above its ${was} at ${base.at}; the ledger only falls, so name the job instead`,
        ]
      : [];
  });
}

/** A module the app or Storybook draws: a test hands Badge a bare label to prove what it draws. */
const shippedModule = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  file.source !== undefined &&
  !/\.(test|spec)\.[jt]sx?$/.test(file.rel);

const sitesOf = (file: CensusFile): BadgeSites =>
  file.source && mayHoldLiteral(file, /Badge/)
    ? badgeSites(file.source)
    : { elements: 0, jobless: [] };

const statusHome = "src/design-system/statusbadge.tsx";

export const rule: CensusRule = {
  name: "badge-jobs",
  corpus: (tree) => tree.files.filter(shippedModule),
  floors: (corpus) => {
    const elements = corpus.reduce(
      (sum, file) => sum + sitesOf(file).elements,
      0,
    );
    const home = corpus.find((file) => file.rel === statusHome);
    const homeSites = home ? sitesOf(home) : undefined;
    return [
      ...(corpus.length > 500 ? [] : ["fewer than 500 modules were read"]),
      ...(elements > 300 ? [] : ["fewer than 300 <Badge> elements were read"]),
      ...(homeSites && homeSites.elements > homeSites.jobless.length
        ? []
        : [`${statusHome} was not read as a Badge that names its job`]),
    ];
  },
  across: (corpus) => {
    const jobless = new Map<string, number[]>();
    for (const file of corpus) {
      const lines = sitesOf(file).jobless;
      if (lines.length > 0) jobless.set(file.rel, lines);
    }
    const ledger = readLedger(
      readFileSync(join(frontendRoot, LEDGER_FILE), "utf8"),
    );
    return [
      ...ledger.problems,
      ...baseFindings(
        ledger.counts,
        baseLedger(),
        new Set(corpus.map((file) => file.rel)),
      ),
      ...ledgerFindings(
        jobless,
        ledger.counts,
        new Set(corpus.map((file) => file.rel)),
      ),
    ];
  },
  advice:
    "A new <Badge> names its job: count, status or category (BADGE_JOBS). " +
    "A module whose count fell lowers its line in census/badge-jobless-waivers.txt " +
    "and JOBLESS_BADGES by the same number; never add a line or raise a count. " +
    "A moved module takes its line to the new path.",
};
