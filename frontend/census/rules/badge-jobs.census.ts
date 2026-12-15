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
import { type CensusFile, type CensusRule, frontendRoot, git } from "../tree";
import { badgeNames, isBadgeTag, uncast } from "./badge-spelling.census";
import { pinnedCountFindings } from "./pinned-count";
import { type BaseText, baseText, gitSaid } from "./story-play-waivers";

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
// jobs lowers its line and this number in the same change. That change also
// rewrites the line directly below this one (pinned-count.ts says why).
// Moved by the list rows that carry one live signal each, and by the schedule rows.
export const JOBLESS_BADGES = 484;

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

// A path git names from the repository root, as the census names it.
const censusPath = (fromRepo: string) =>
  fromRepo.startsWith("frontend/")
    ? fromRepo.slice("frontend/".length)
    : `../${fromRepo}`;

/** Each module git saw renamed since the base: its new path to its old one. */
export function renamesSince(
  base: string,
  run: typeof git = git,
): Map<string, string> {
  const listed = run([
    "diff",
    "-M",
    "--name-status",
    "-z",
    base,
    "--",
    "frontend",
    "extensions",
  ]);
  // -z leaves paths unquoted: a status, then one path, or two for a rename or copy.
  const fields = listed.split("\0");
  const renames = new Map<string, string>();
  for (let at = 0; at < fields.length; ) {
    const status = fields[at] ?? "";
    const paths = /^[RC]/.test(status) ? 2 : 1;
    const from = fields[at + 1];
    const to = fields[at + 2];
    if (status.startsWith("R") && from && to) {
      renames.set(censusPath(to), censusPath(from));
    }
    at += 1 + paths;
  }
  return renames;
}

/** The base and its renames; a diff git refuses leaves the base unread. */
export function baseWithRenames(
  base: BaseText,
  run: typeof git = git,
): Readonly<{ base: BaseText; renames: ReadonlyMap<string, string> }> {
  if (base.kind !== "text") return { base, renames: new Map() };
  try {
    return { base, renames: renamesSince(base.base, run) };
  } catch (refused) {
    if (!(refused instanceof Error)) throw refused;
    const why = `the renames since ${base.at} cannot be read (${gitSaid(refused)})`;
    return { base: { kind: "unread", why }, renames: new Map() };
  }
}

// A hand edit could raise one module's line and lower another's at the same
// total. So each line is held against the same ledger at the base.
export function baseFindings(
  ledger: ReadonlyMap<string, number>,
  base: BaseText,
  renames: ReadonlyMap<string, string>,
): string[] {
  if (base.kind === "unread") {
    return [
      `${LEDGER_FILE}: ${base.why}, so the ledger cannot be checked against its base`,
    ];
  }
  if (base.kind !== "text") return [];
  const before = readLedger(base.text).counts;
  // A renamed module keeps the line it left, once: the old path must be gone.
  const carried = (path: string) => {
    const from = renames.get(path);
    return from !== undefined && !ledger.has(from)
      ? before.get(from)
      : undefined;
  };
  return [...ledger].flatMap(([path, count]) => {
    const was = before.get(path) ?? carried(path);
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
