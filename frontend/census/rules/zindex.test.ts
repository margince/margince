// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { srcDir } from "../tree";
import { offLadder, onTheLadder, rungs } from "./zindex.census";

describe("the ladder itself", () => {
  const tokens = readFileSync(
    join(srcDir, "design-system", "tokens.css"),
    "utf8",
  );

  it("climbs: each rung stands above the one declared before it", () => {
    const values = [...tokens.matchAll(/--z-[a-z-]+\s*:\s*(\d+)/g)].map((m) =>
      Number(m[1]),
    );
    expect(values.length).toBeGreaterThan(5);
    expect(values).toEqual([...values].sort((a, b) => a - b));
    expect(new Set(values).size).toBe(values.length);
  });

  it("starts above the numbers a component keeps for itself", () => {
    const lowest = Math.min(
      ...[...tokens.matchAll(/--z-[a-z-]+\s*:\s*(\d+)/g)].map((m) =>
        Number(m[1]),
      ),
    );
    expect(lowest).toBeGreaterThan(3);
  });
});

describe("a stacking value", () => {
  const ladder = new Set(["--z-menu", "--z-overlay"]);
  const cases: { value: string; ok: boolean }[] = [
    { value: "var(--z-menu)", ok: true },
    { value: "calc(var(--z-overlay) + 1)", ok: true },
    { value: "2", ok: true },
    { value: "-1", ok: true },
    { value: "auto", ok: true },
    { value: "50", ok: false },
    { value: "9999", ok: false },
    { value: "var(--z-nowhere)", ok: false },
    { value: "calc(var(--z-overlay) + 10)", ok: false },
    { value: "calc(var(--z-overlay) * 2)", ok: false },
    { value: "calc(var(--z-overlay) + var(--z-menu))", ok: false },
    { value: "calc(var(--z-overlay) - 1)", ok: true },
  ];
  for (const c of cases) {
    it(`${c.value} is ${c.ok ? "on" : "off"} the ladder`, () => {
      expect(onTheLadder(c.value, ladder)).toBe(c.ok);
    });
  }

  it("is read in a stylesheet with its line, and not in a comment", () => {
    const css = "/* z-index: 99; */\n.a {\n  z-index: 40;\n}";
    expect(offLadder({ rel: "src/a.css", text: css }, ladder)).toEqual([
      "src/a.css:3  stacks at 40, not a --z-* rung",
    ]);
  });

  it("reads a rung through !important, which is a priority and not the value", () => {
    const css =
      ".a { z-index: var(--z-menu) !important; }\n.b { z-index: 40 !important; }";
    expect(offLadder({ rel: "src/a.css", text: css }, ladder)).toEqual([
      "src/a.css:2  stacks at 40 !important, not a --z-* rung",
    ]);
  });

  it("is read in a style object a module hands React", () => {
    const tsx = "const s = { zIndex: 1000 };\nconst t = { zIndex: 1 };";
    expect(offLadder({ rel: "src/a.tsx", text: tsx }, ladder)).toEqual([
      "src/a.tsx:1  stacks at 1000, not a --z-* rung",
    ]);
  });

  it("reads the rungs tokens.css declares", () => {
    expect([...rungs(":root { --z-menu: 35; --zoom: 2; }")]).toEqual([
      "--z-menu",
    ]);
  });
});
