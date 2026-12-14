// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A ledger pins each file's count of a finding that stood when its rule
// landed, and a count only falls. The rules that keep one differ in what they
// count and how they say it, never in how the ledger is read or held.

import { type BaseText, baseText, gitSaid } from "./rules/story-play-waivers";
import { git } from "./tree";

export type Ledger = Readonly<{
  counts: ReadonlyMap<string, number>;
  /** Each line that is not `<path> <count>`, as the finding to print. */
  problems: readonly string[];
}>;

const LEDGER_LINE = /^(\S+) ([1-9]\d*)$/;

/** The pinned count of each file, from lines of `<path from frontend/> <count>`. */
export function readLedger(text: string, file: string): Ledger {
  const counts = new Map<string, number>();
  const problems: string[] = [];
  text.split("\n").forEach((line, at) => {
    const trimmed = line.trim();
    if (trimmed === "" || trimmed.startsWith("#")) return;
    const parsed = LEDGER_LINE.exec(trimmed);
    const where = `${file}:${at + 1}`;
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

export type Site = Readonly<{ line: number; what: string }>;

export type LedgerWords = Readonly<{
  /** The ledger's path from frontend/. */
  file: string;
  /** The pinned total's name and home, as the finding names them. */
  pin: string;
  /** What the ledger counts, in the plural: `jobless badges`. */
  noun: string;
  /** Why a read file has no line left: `it names every job`. */
  cleared: string;
  /** What to do instead of raising a count: `name the job`. */
  fix: string;
}>;

// More sites than a file's pin fail, even when another file lost one.
// Fewer ask for the pin to come down, so the slack cannot be spent again.
export function ledgerFindings(
  sites: ReadonlyMap<string, readonly Site[]>,
  ledger: ReadonlyMap<string, number>,
  read: ReadonlySet<string>,
  pinned: number,
  words: LedgerWords,
): string[] {
  const out: string[] = [];
  for (const [path, found] of sites) {
    const kept = ledger.get(path) ?? 0;
    if (found.length > kept) {
      out.push(
        ...found.map(
          (site) =>
            `${path}:${site.line}  ${site.what}; the ledger keeps ${kept} here`,
        ),
      );
    } else if (found.length < kept) {
      out.push(`${path}: lower its count in ${words.file} to ${found.length}`);
    }
  }
  for (const path of ledger.keys()) {
    if (!read.has(path)) {
      out.push(
        `${path}: delete its line in ${words.file}, no such module is read`,
      );
    } else if (!sites.has(path)) {
      out.push(`${path}: delete its line in ${words.file}, ${words.cleared}`);
    }
  }
  const total = [...ledger.values()].reduce((sum, count) => sum + count, 0);
  if (total > pinned) {
    out.push(
      `${words.file} keeps ${total} ${words.noun} and the pin is ${pinned}; the ledger only falls, so ${words.fix} instead`,
    );
  } else if (total < pinned) {
    out.push(
      `${words.file} keeps ${total} ${words.noun}; lower ${words.pin} to ${total}`,
    );
  }
  return out;
}

/** The ledger at the base; a skipped or absent base is said once, as a notice. */
export function baseLedger(
  rule: string,
  file: string,
  env: NodeJS.ProcessEnv = process.env,
  run: typeof git = git,
): BaseText {
  const base = baseText(`frontend/${file}`, env, run);
  if (base.kind === "skipped") {
    console.warn(`${rule}: ${base.notice}`);
  } else if (base.kind === "absent") {
    console.warn(
      `${rule}: ${file} is new at ${base.at}, so its lines are not held against a base`,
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
  words: LedgerWords,
): string[] {
  if (base.kind === "unread") {
    return [
      `${words.file}: ${base.why}, so the ledger cannot be checked against its base`,
    ];
  }
  if (base.kind !== "text") return [];
  const before = readLedger(base.text, words.file).counts;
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
        `${words.file}: ${path} is not in the ledger at ${base.at}; the ledger only falls, so ${words.fix} instead`,
      ];
    }
    return count > was
      ? [
          `${words.file}: ${path} keeps ${count}, above its ${was} at ${base.at}; the ledger only falls, so ${words.fix} instead`,
        ]
      : [];
  });
}
