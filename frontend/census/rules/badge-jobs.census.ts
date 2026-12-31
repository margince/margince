// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A `<Badge>` that names no `job` draws the plain soft pill. The ledger pins
// each module's count of them, and a count only falls. A Badge handed on as a
// value hides its job from the count, so it fails outright.
// The views' `badge()` (src/mcp-apps/badge.ts) is a DOM builder of the soft
// look alone, with no jobs to name, so this rule reads React elements only.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { mayHoldLiteral } from "../../scripts/lib/literal-text";
import type { BaseText } from "../base-text";
import {
  baseWithRenames,
  ledgerFindings as countedFindings,
  type Ledger,
  type LedgerWords,
  readLedger as readLedgerText,
  baseFindings as sharedBaseFindings,
  baseLedger as sharedBaseLedger,
} from "../ledger";
import { type CensusFile, type CensusRule, frontendRoot, git } from "../tree";
import { badgeNames, isBadgeTag, uncast } from "./badge-spelling.census";
import { pinnedCountFindings } from "./pinned-count";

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
      spread.properties.some((member) => {
        const key = member.name;
        return (
          key !== undefined &&
          (ts.isIdentifier(key) || ts.isStringLiteral(key)) &&
          key.text === "job"
        );
      })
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

// A position that names Badge without handing it on: a declaration's own name,
// an object key, or a story file's meta `component`. The stories draw that one.
function namesWithoutHanding(node: ts.Node, inStories: boolean): boolean {
  const parent = node.parent;
  if (
    ts.isImportSpecifier(parent) ||
    ts.isImportClause(parent) ||
    ts.isJsxAttribute(parent)
  ) {
    return true;
  }
  // A re-export or a destructuring that renames Badge hides it from the next reader.
  if (ts.isExportSpecifier(parent) || ts.isBindingElement(parent)) {
    return parent.name.getText() === "Badge";
  }
  if (ts.isPropertyAssignment(parent)) {
    return (
      parent.name === node ||
      (inStories &&
        parent.name.getText() === "component" &&
        parent.initializer === node)
    );
  }
  if (
    (ts.isJsxOpeningElement(parent) ||
      ts.isJsxSelfClosingElement(parent) ||
      ts.isJsxClosingElement(parent)) &&
    parent.tagName === node
  ) {
    return true;
  }
  return (
    Reflect.get(parent, "name") === node &&
    !ts.isPropertyAccessExpression(parent) &&
    !ts.isShorthandPropertyAssignment(parent)
  );
}

/**
 * The line of each reference to Badge in value position: anywhere but a JSX
 * tag, an import or export, a declaration's name, or a type.
 */
export function badgeHandedOn(source: ts.SourceFile): number[] {
  const names = badgeNames(source);
  const inStories = /\.stories\.tsx?$/.test(source.fileName);
  const lines: number[] = [];
  const visit = (node: ts.Node): void => {
    if (ts.isTypeNode(node) && !ts.isExpressionWithTypeArguments(node)) return;
    const reference =
      (ts.isPropertyAccessExpression(node) && node.name.text === "Badge") ||
      (ts.isIdentifier(node) &&
        names.has(node.text) &&
        !(
          ts.isPropertyAccessExpression(node.parent) &&
          node.parent.name === node
        ));
    if (reference && !namesWithoutHanding(node, inStories)) {
      lines.push(
        source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1,
      );
      return;
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return lines;
}

const LEDGER_WORDS: LedgerWords = {
  file: LEDGER_FILE,
  pin: "JOBLESS_BADGES in badge-jobs.census.ts",
  noun: "jobless badges",
  cleared: "it names every job",
  fix: "name the job",
};

/** The pinned count of each module, from lines of `<path from frontend/> <count>`. */
export const readLedger = (text: string): Ledger =>
  readLedgerText(text, LEDGER_FILE);

// The sum of the ledger's counts. It may only fall: a module that names its
// jobs lowers its line and this number in the same change. That change also
// rewrites the line directly below this one (pinned-count.ts says why).
// Moved by the badges of a company's website read, which name their jobs, and of its growth fit inputs, which are gone.
export const JOBLESS_BADGES = 423;

export function ledgerFindings(
  jobless: ReadonlyMap<string, readonly number[]>,
  ledger: ReadonlyMap<string, number>,
  read: ReadonlySet<string>,
  pinned = JOBLESS_BADGES,
): string[] {
  const sites = new Map(
    [...jobless].map(([path, lines]) => [
      path,
      lines.map((line) => ({ line, what: "<Badge> names no job" })),
    ]),
  );
  return countedFindings(sites, ledger, read, pinned, LEDGER_WORDS);
}

/** The ledger at the base; a skipped or absent base is said once, as a notice. */
export const baseLedger = (
  env: NodeJS.ProcessEnv = process.env,
  run: typeof git = git,
): BaseText => sharedBaseLedger("badge-jobs", LEDGER_FILE, env, run);

export const baseFindings = (
  ledger: ReadonlyMap<string, number>,
  base: BaseText,
  renames: ReadonlyMap<string, string>,
): string[] => sharedBaseFindings(ledger, base, renames, LEDGER_WORDS);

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
    const { base, renames } = baseWithRenames(baseLedger());
    const handedOn = corpus.flatMap((file) =>
      file.source && mayHoldLiteral(file, /Badge/)
        ? badgeHandedOn(file.source).map(
            (line) =>
              `${file.rel}:${line}  Badge is handed on as a value, which hides its job`,
          )
        : [],
    );
    return [
      ...handedOn,
      ...ledger.problems,
      ...baseFindings(ledger.counts, base, renames),
      ...pinnedCountFindings(
        "census/rules/badge-jobs.census.ts",
        "JOBLESS_BADGES",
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
    "and JOBLESS_BADGES by the same number, rewriting the line above JOBLESS_BADGES; never add a line or raise a count. " +
    "A module moved with git mv takes its line to the new path. " +
    "Draw a Badge as <Badge job=…>; never hand Badge on as a value (an alias, an argument, a prop, a default).",
};
