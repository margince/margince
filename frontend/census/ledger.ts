// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A ledger pins each file's count of a finding that stood when its rule
// landed, and a count only falls. The rules that keep one differ in what they
// count and how they say it, never in how the ledger is read or held.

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
