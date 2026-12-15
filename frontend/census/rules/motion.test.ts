// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { moduleStrays, offLadder, sheetStrays } from "./motion.census";

describe("a motion value off the ladder", () => {
  const cases: {
    name: string;
    property: string;
    value: string;
    off: string[];
  }[] = [
    {
      name: "a duration and a curve from the ladder",
      property: "transition",
      value: "background var(--dur-state) var(--ease-in-out)",
      off: [],
    },
    {
      name: "a duration written out",
      property: "transition",
      value: "opacity 0.15s var(--ease-out)",
      off: ["0.15s"],
    },
    {
      name: "a fallback that disagrees with its rung",
      property: "transition",
      value: "opacity var(--dur-enter, 0.15s)",
      off: ["0.15s"],
    },
    {
      name: "a keyword curve, once however often it is written",
      property: "transition",
      value: "background var(--dur-state) ease, color var(--dur-state) ease",
      off: ["ease"],
    },
    {
      name: "a curve written out",
      property: "animation",
      value: "rise var(--dur-enter) cubic-bezier(0.23, 1, 0.32, 1) both",
      off: ["cubic-bezier(0.23, 1, 0.32, 1)"],
    },
    {
      name: "linear, steps() and a zero, which choose no curve or length",
      property: "animation",
      value:
        "turn var(--dur-sheen) linear 0s infinite, tick var(--dur-move) steps(4)",
      off: [],
    },
    {
      name: "a local rung a custom property declares",
      property: "--glide",
      value: "720ms",
      off: ["720ms"],
    },
    {
      name: "a negative delay, which offsets as far as a positive one",
      property: "animation-delay",
      value: "-0.2s",
      off: ["-0.2s"],
    },
    {
      name: "a duration in exponent form, which CSS reads as a number",
      property: "transition-duration",
      value: "1e-3s, 1.5E2ms",
      off: ["1e-3s", "1.5E2ms"],
    },
    {
      name: "a signed zero, which offsets nothing",
      property: "animation-delay",
      value: "-0s",
      off: [],
    },
    {
      name: "a keyword curve a custom property holds for a later var()",
      property: "--curve",
      value: "ease-out",
      off: ["ease-out"],
    },
    {
      name: "a custom property whose name holds a keyword",
      property: "--ease-local",
      value: "var(--ease-out)",
      off: [],
    },
    {
      name: "a keyword, a unit and a curve in capitals",
      property: "transition",
      value: "opacity 0.2S EASE-OUT, color 1MS Cubic-Bezier(0, 0, 1, 1)",
      off: ["Cubic-Bezier(0, 0, 1, 1)", "EASE-OUT", "0.2S", "1MS"],
    },
    {
      name: "a keyword inside a quoted string",
      property: "--label",
      value: "\"ease 0.3s\" 'ease-in'",
      off: [],
    },
  ];

  for (const c of cases) {
    it(c.name, () => {
      expect(offLadder(c.value)).toEqual(c.off);
    });
  }
});

describe("the stylesheet scan", () => {
  it("names the line of each declaration and reads no comment", () => {
    const css = [
      "/* a note that says 0.3s ease",
      "   across two lines */",
      ".a {",
      "  transition: opacity 0.3s ease;",
      "  color: var(--text);",
      "}",
      ".b { animation: spin 1s linear infinite; }",
    ].join("\n");
    expect(sheetStrays("src/a.css", css)).toEqual([
      { line: 4, what: "`transition` writes ease, 0.3s where a rung belongs" },
      { line: 7, what: "`animation` writes 1s where a rung belongs" },
    ]);
  });

  it("reads a declaration name in capitals", () => {
    expect(
      sheetStrays("src/a.css", ".a { TRANSITION: opacity 0.3s; }"),
    ).toEqual([
      { line: 1, what: "`TRANSITION` writes 0.3s where a rung belongs" },
    ]);
  });

  it("leaves a property that only ends in a motion word alone", () => {
    expect(sheetStrays("src/a.css", ".a { view-transition-name: x; }")).toEqual(
      [],
    );
  });
});

describe("the module scan", () => {
  it("finds a curve a module hands the Web Animations API", () => {
    const ts = [
      "// cubic-bezier(0, 0, 1, 1) in a comment draws nothing",
      'const DRAW = "cubic-bezier(0.33, 1, 0.68, 1)";',
    ].join("\n");
    expect(moduleStrays("src/a.ts", ts)).toEqual([
      { line: 2, what: "a curve written out, not an --ease-* rung" },
    ]);
  });
});
