// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { unguarded } from "./reduced-motion.census";

const names = (css: string) => unguarded(css).map((hit) => hit.selector);

describe("a motion that survives reduced motion", () => {
  it("flags a colour transition with no reduce block", () => {
    expect(names(".a { transition: background 140ms; }")).toEqual([".a"]);
  });

  it("passes a transition the reduce block turns off", () => {
    const css = `.a { transition: background 140ms; }
      @media (prefers-reduced-motion: reduce) { .a { transition: none; } }`;
    expect(names(css)).toEqual([]);
  });

  it("lets an opacity-only fade stay", () => {
    expect(names(".a { transition: opacity 140ms; }")).toEqual([]);
  });

  it("flags a selector in a list that the reduce block leaves out", () => {
    const css = `.a, .b { transition: color 1s; }
      @media (prefers-reduced-motion: reduce) { .a { transition: none; } }`;
    expect(names(css)).toEqual([".b"]);
  });

  it("reads :is() as one selector per alternative on both sides", () => {
    const css = `.r :is(.x, .y) { transition: height 1s; }
      @media (prefers-reduced-motion: reduce) { .r .x, .r .y { transition: none; } }`;
    expect(names(css)).toEqual([]);
  });

  it("flags an animation whose keyframes move, not one that only fades", () => {
    const css = `.moves { animation: slide 1s; }
      .fades { animation: fade 1s ease both; }
      @keyframes slide { from { transform: none; } }
      @keyframes fade { from { opacity: 0; } }`;
    expect(names(css)).toEqual([".moves"]);
  });

  it("leaves a rule that only applies when the script chose motion", () => {
    expect(names('.a[data-motion="in"] { transition: transform 1s; }')).toEqual(
      [],
    );
  });

  it("leaves a rule inside a no-preference query", () => {
    const css =
      "@media (prefers-reduced-motion: no-preference) { .a { transition: transform 1s; } }";
    expect(names(css)).toEqual([]);
  });
});
