// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { pinFindings, pinIn, pinnedCountFindings } from "./pinned-count";

const FILE = "frontend/census/rules/x.census.ts";
const source = (above: string, value: string) =>
  `// Why the count is pinned.\n${above}\nexport const COUNT = ${value};\n`;
const atBase = (text: string) =>
  ({ kind: "text", text, at: "abc1234567", base: "abc1234567890" }) as const;

describe("pinned-count", () => {
  it("reads the number and the comment line directly above it", () => {
    expect(pinIn(source("// Moved by A.", "1_000"), "COUNT")).toEqual({
      value: "1_000",
      above: "// Moved by A.",
    });
    expect(pinIn("\nexport const COUNT = 3;\n", "COUNT")).toBeUndefined();
    expect(pinIn("export const COUNTS = 3;\n", "COUNT")).toBeUndefined();
  });

  it("fails a number that moved under the line the base had", () => {
    const base = atBase(source("// Moved by A.", "307"));
    expect(
      pinFindings(FILE, "COUNT", source("// Moved by A.", "308"), base),
    ).toEqual([
      `${FILE}: COUNT moved from 307 to 308 under an unchanged line; ` +
        "rewrite the comment line directly above it to say what moved it, so a branch that moves it too conflicts with this one",
    ]);
  });

  it("passes a move that rewrote the line, and a line rewritten alone", () => {
    const base = atBase(source("// Moved by A.", "307"));
    expect(
      pinFindings(FILE, "COUNT", source("// Moved by B.", "308"), base),
    ).toEqual([]);
    expect(
      pinFindings(FILE, "COUNT", source("// Moved by B.", "307"), base),
    ).toEqual([]);
  });

  it("fails a pin it cannot read, and a base it cannot read", () => {
    expect(
      pinFindings(FILE, "COUNT", "export const COUNT = 3;\n", {
        kind: "absent",
        at: "abc1234567",
      }),
    ).toEqual([
      `${FILE}: COUNT is not pinned as \`export const COUNT = <n>;\` directly below a comment line`,
    ]);
    expect(
      pinFindings(FILE, "COUNT", source("// Moved by A.", "3"), {
        kind: "unread",
        why: "the base abc cannot be read (fatal: bad object)",
      }),
    ).toEqual([
      `${FILE}: the base abc cannot be read (fatal: bad object), so COUNT cannot be checked against its base`,
    ]);
  });

  it("holds nothing against a file or a pin the base does not have", () => {
    const now = source("// Moved by A.", "3");
    expect(
      pinFindings(FILE, "COUNT", now, { kind: "absent", at: "abc1234567" }),
    ).toEqual([]);
    expect(
      pinFindings(FILE, "COUNT", now, atBase("export const OTHER = 1;\n")),
    ).toEqual([]);
  });

  // git is the boundary: the stub plays a clone whose base has the pins the
  // rules hold today, so each rule's own pin is found and passes.
  it("finds both pins the census holds in their own sources", () => {
    for (const [file, name] of [
      ["census/rules/settingsstories.census.ts", "SETTINGS_STORY_COUNT"],
      ["census/rules/badge-jobs.census.ts", "JOBLESS_BADGES"],
    ] as const) {
      const absent = (args: readonly string[]) =>
        args[0] === "merge-base" ? "abc1234567890" : "";
      expect(pinnedCountFindings(file, name, {}, absent)).toEqual([]);
    }
  });
});
