// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { git } from "./tree";

// A file as it stood at the base a change is judged against. Ledgers and pinned
// counts compare with it, because each may move one way only.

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
      : { skip: `${why}; the base check is skipped` };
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
