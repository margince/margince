// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { stable } from "../../src/format/collate";
import { frontendRoot, git } from "../tree";

// The story-play-tags waiver list: its lines, the pin on its length, and the
// list at the base, so a change can only take lines away.

export const counted = (count: number, noun: string) =>
  `${count} ${noun}${count === 1 ? "" : "s"}`;

export const waiverPath = join(
  frontendRoot,
  "census",
  "story-play-tags-waivers.txt",
);
export const WAIVER_FILE = "census/story-play-tags-waivers.txt";
const WAIVER_LINE = /^\S+\.stories\.tsx?#[A-Za-z_$][\w$]*$/;

export type Waivers = Readonly<{
  lines: ReadonlyMap<string, number>;
  problems: readonly string[];
}>;

/** The waived story keys, each with its line. A line in another shape, a
 * second copy or a line out of order is a problem, so a typo waives nothing. */
export function readWaivers(text: string): Waivers {
  const lines = new Map<string, number>();
  const problems: string[] = [];
  let previous = "";
  text.split("\n").forEach((raw, at) => {
    const key = raw.trim();
    if (key === "" || key.startsWith("#")) return;
    const line = `${WAIVER_FILE}:${at + 1}`;
    if (!WAIVER_LINE.test(key)) {
      problems.push(
        `${line} is not \`<path from the repository root>#<story export>\`: ${key}`,
      );
    } else if (lines.has(key)) {
      problems.push(`${line} lists ${key} a second time: remove the line`);
    } else {
      if (stable(previous, key) > 0) {
        problems.push(`${line} ${key} is out of order: keep the list sorted`);
      }
      lines.set(key, at + 1);
    }
    previous = key;
  });
  return { lines, problems };
}

export type BaseList =
  | Readonly<{ kind: "list"; keys: ReadonlySet<string>; at: string }>
  | Readonly<{ kind: "absent" }>
  | Readonly<{ kind: "skipped"; notice: string }>
  | Readonly<{ kind: "unread"; why: string }>;

const WAIVERS_FROM_REPO = `frontend/${WAIVER_FILE}`;

// CI=false or CI=0 is a local run, as check-ds-spacing.sh reads it.
const inCi = (env: NodeJS.ProcessEnv) =>
  !!env.CI && env.CI !== "false" && env.CI !== "0";

/** The first line git wrote, or the error itself when git never ran. */
export function gitSaid(refused: Error): string {
  const stderr: unknown = Reflect.get(refused, "stderr");
  const text =
    typeof stderr === "string" && stderr.trim() !== ""
      ? stderr
      : refused.message;
  return text.trim().split("\n")[0] ?? "";
}

type Resolved =
  | Readonly<{ base: string }>
  | Readonly<{ unread: string }>
  | Readonly<{ skip: string }>;

// No base outside CI skips the comparison with a notice, and in CI fails, as
// check-ds-spacing.sh does. A named base must be a commit everywhere.
function resolveBase(env: NodeJS.ProcessEnv, run: typeof git): Resolved {
  const named = env.CENSUS_BASE;
  if (named?.startsWith("-")) {
    return { unread: `CENSUS_BASE=${named} is not a commit name` };
  }
  try {
    return named
      ? { base: run(["rev-parse", "--verify", `${named}^{commit}`]).trim() }
      : { base: run(["merge-base", "origin/main", "HEAD"]).trim() };
  } catch (refused) {
    if (!(refused instanceof Error)) throw refused;
    const said = gitSaid(refused);
    if (named) {
      return {
        unread: `CENSUS_BASE=${named} is not a commit in this clone (${said}); fetch it before the census`,
      };
    }
    const why = `no base to compare with (${said})`;
    return inCi(env)
      ? {
          unread: `${why}; set CENSUS_BASE to the commit this change is judged against`,
        }
      : { skip: `${why}; the waiver list's base check is skipped` };
  }
}

export type BaseText =
  | Readonly<{ kind: "text"; text: string; at: string; base: string }>
  | Readonly<{ kind: "absent"; at: string }>
  | Readonly<{ kind: "skipped"; notice: string }>
  | Readonly<{ kind: "unread"; why: string }>;

/**
 * A file, by its path from the repository root, at the base a change is judged
 * against. That base is CENSUS_BASE, which CI sets, or the merge base with origin/main.
 */
export function baseText(
  fromRepo: string,
  env: NodeJS.ProcessEnv,
  run: typeof git,
): BaseText {
  const resolved = resolveBase(env, run);
  if ("unread" in resolved) return { kind: "unread", why: resolved.unread };
  if ("skip" in resolved) return { kind: "skipped", notice: resolved.skip };
  const at = resolved.base.slice(0, 10);
  try {
    const listed = run([
      "ls-tree",
      "--name-only",
      resolved.base,
      "--",
      fromRepo,
    ]);
    if (listed.trim() === "") return { kind: "absent", at };
    return {
      kind: "text",
      text: run(["show", `${resolved.base}:${fromRepo}`]),
      at,
      base: resolved.base,
    };
  } catch (refused) {
    if (!(refused instanceof Error)) throw refused;
    // A base that resolved but cannot be read fails everywhere: only an
    // implicit base that never resolved may skip.
    return {
      kind: "unread",
      why: `the base ${at} cannot be read (${gitSaid(refused)})`,
    };
  }
}

/** The waiver list at the base. A list the base lacks is new, so every line passes. */
export function baseList(
  env: NodeJS.ProcessEnv = process.env,
  run: typeof git = git,
): BaseList {
  const base = baseText(WAIVERS_FROM_REPO, env, run);
  if (base.kind === "skipped") return skipped(base.notice);
  if (base.kind === "absent") return { kind: "absent" };
  if (base.kind === "unread") return base;
  return {
    kind: "list",
    keys: new Set(readWaivers(base.text).lines.keys()),
    at: base.at,
  };
}

function skipped(notice: string): BaseList {
  console.warn(`story-play-tags: ${notice}`);
  return { kind: "skipped", notice };
}

// A line the base's list lacks would let a change swap a tagged play for an
// untagged one at the same count.
export function baseFindings(waivers: Waivers, base: BaseList): string[] {
  if (base.kind === "unread") {
    return [
      `${WAIVER_FILE}: ${base.why}, so the list cannot be checked against its base`,
    ];
  }
  if (base.kind !== "list") return [];
  return [...waivers.lines]
    .filter(([key]) => !base.keys.has(key))
    .map(
      ([key, line]) =>
        `${WAIVER_FILE}:${line} ${key} is not on the list at ${base.at}; the list only shrinks, so tag the play instead`,
    );
}

export function pinFindings(waived: number, pinned: number): string[] {
  if (waived > pinned) {
    return [
      `${WAIVER_FILE} waives ${counted(waived, "play")} and the pin is ${pinned}; the list only shrinks, so tag the play instead`,
    ];
  }
  return waived < pinned
    ? [
        `${WAIVER_FILE} waives ${counted(waived, "play")}; lower WAIVED_PLAYS in story-play-tags.census.ts to ${waived}`,
      ]
    : [];
}
