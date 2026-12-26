// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { baseText } from "./base-text";

const FILE = "frontend/census/list.txt";

// git is the boundary here: each stub plays a clone in one state.
const refuses =
  (said: string) =>
  (args: readonly string[]): string => {
    throw Object.assign(new Error(`git ${args[0]} failed`), {
      stderr: `${said}\nmore`,
    });
  };

describe("a file at the base a change is judged against", () => {
  it("reads the file at the merge base with origin/main", () => {
    const run = (args: readonly string[]): string => {
      if (args[0] === "merge-base") return "abc1234567890\n";
      return args[0] === "ls-tree" ? `${FILE}\n` : "a line\n";
    };
    expect(baseText(FILE, {}, run)).toEqual({
      kind: "text",
      text: "a line\n",
      at: "abc1234567",
      base: "abc1234567890",
    });
  });

  it("says a file the base lacks is absent", () => {
    const run = (args: readonly string[]): string =>
      args[0] === "merge-base" ? "abc1234567890" : "";
    expect(baseText(FILE, {}, run)).toEqual({
      kind: "absent",
      at: "abc1234567",
    });
  });

  it("skips outside CI when no base resolves, and is unread in CI", () => {
    const noOrigin = refuses("fatal: Not a valid object name origin/main");
    expect(baseText(FILE, {}, noOrigin)).toEqual({
      kind: "skipped",
      notice:
        "no base to compare with (fatal: Not a valid object name origin/main); the base check is skipped",
    });
    expect(baseText(FILE, { CI: "false" }, noOrigin).kind).toBe("skipped");
    expect(baseText(FILE, { CI: "0" }, noOrigin).kind).toBe("skipped");
    expect(baseText(FILE, { CI: "true" }, noOrigin)).toEqual({
      kind: "unread",
      why: "no base to compare with (fatal: Not a valid object name origin/main); set CENSUS_BASE to the commit this change is judged against",
    });
  });

  it("refuses a named base that is no commit, everywhere", () => {
    expect(
      baseText(FILE, { CENSUS_BASE: "abc" }, refuses("fatal: bad revision")),
    ).toEqual({
      kind: "unread",
      why: "CENSUS_BASE=abc is not a commit in this clone (fatal: bad revision); fetch it before the census",
    });
  });

  it("refuses a base that resolved but cannot be read, locally too", () => {
    const run = (args: readonly string[]): string => {
      if (args[0] === "merge-base") return "abc1234567890";
      if (args[0] === "ls-tree") return `${FILE}\n`;
      return refuses("fatal: bad object")(args);
    };
    expect(baseText(FILE, {}, run)).toEqual({
      kind: "unread",
      why: "the base abc1234567 cannot be read (fatal: bad object)",
    });
  });

  it("refuses a base shaped like an option before git sees it", () => {
    const untouched = (args: readonly string[]): string => {
      throw new Error(`git ran with ${args.join(" ")}`);
    };
    expect(baseText(FILE, { CENSUS_BASE: "--output=x" }, untouched)).toEqual({
      kind: "unread",
      why: "CENSUS_BASE=--output=x is not a commit name",
    });
  });

  it("names what failed when git itself does not run", () => {
    const missing = (): string => {
      throw new Error("spawnSync git ENOENT");
    };
    expect(baseText(FILE, { CI: "true" }, missing)).toEqual({
      kind: "unread",
      why: "no base to compare with (spawnSync git ENOENT); set CENSUS_BASE to the commit this change is judged against",
    });
  });
});
