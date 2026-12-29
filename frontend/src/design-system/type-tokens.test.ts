// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { declaredValues } from "../../scripts/lib/css-rules";
import { rulesIn } from "../testing/css";
import { normalize, parseBlock, tokenDecls, tokensCss } from "./tokens-testing";

// The TYPE half of tokens.css: the three weights, the ten size shorthands that
// read them, and the geometry of the one control size. Split from
// tokens.test.ts, which pins the Ledger-Green palette — two subjects that share
// a sheet and nothing else, and one file holding both had grown past the point
// where a reader could hold it.
//
// This is the inside of the rule census/rules/type-source.census.ts holds everywhere else.
// That gate refuses a size, leading, weight or tracking spelled by value in any
// file but this one; something still has to say what tokens.css itself may say,
// and a sheet nobody checks is the one place a second spelling can hide in
// plain sight — it would be the SOURCE of the drift rather than a copy of it.

describe("the type scale and the control geometry", () => {
  const light = parseBlock(tokenDecls, ":root");

  // Declared in the block every document gets, not in one a device may not
  // match. tokens.test.ts holds the layout half of the same obligation.
  it("declares every level unconditionally", () => {
    for (const name of [
      "--fontWeightRegular",
      "--fontWeightMedium",
      "--fontWeightBold",
      "--fontBodyLarge",
      "--paragraphSpacingLarge",
      "--fontBody",
      "--paragraphSpacing",
      "--fontBodySmall",
      "--paragraphSpacingSmall",
      "--fontKeycap",
      "--fontAttribution",
      "--fontHeadingXXLarge",
      "--fontHeadingXLarge",
      "--fontHeadingLarge",
      "--fontHeadingMedium",
      "--fontHeadingSmall",
      "--fontHeadingXSmall",
      "--fontHeadingXXSmall",
      "--fontDisplayXLarge",
      "--fontDisplayLarge",
      "--fontDisplayMedium",
      "--fontDisplayFigure",
      "--fontPlateFigure",
      "--fontPlateLeadFigure",
      "--fontLead",
      "--fontVoice",
      "--fontAiChip",
      "--fontFamilyBody",
      "--fontFamilySerif",
      "--letterSpacingSerif",
      "--fontFeaturesSerif",
      "--fontPaper",
      "--controlHeight",
      "--controlPaddingX",
      "--controlGap",
      "--controlIcon",
      "--inputHeight",
      "--inputPaddingX",
      "--inputPaddingY",
    ]) {
      expect(light[name], `${name} missing from :root`).toBeTruthy();
    }
  });

  // The weights and the control geometry, by value. A role token whose name
  // survives a retune that silently changed what it means is worse than no
  // token: every call site keeps reading it and the product moves under them.
  it("declares the three weights and the one control geometry", () => {
    const want: Readonly<Record<string, string>> = {
      "--fontWeightRegular": "400",
      "--fontWeightMedium": "500",
      "--fontWeightBold": "700",
      "--controlHeight": "32px",
      "--controlPaddingX": "var(--space-3)",
      "--controlGap": "6px",
      "--controlIcon": "16px",
      // A field is the control height: 20px of line, 4px of padding top and
      // bottom, 1px of edge on each side, and 2px to spare.
      "--inputHeight": "var(--controlHeight)",
      "--inputPaddingX": "6px",
      "--inputPaddingY": "var(--space-1)",
    };
    for (const [name, value] of Object.entries(want)) {
      expect(normalize(light[name] ?? ""), name).toBe(normalize(value));
    }
  });

  // iOS Safari zooms the page on a focused field whose text is under 16px.
  it("sets a field's text at body size, and at 16px under a coarse pointer", () => {
    const sizes = rulesIn(tokensCss).flatMap((rule) =>
      declaredValues(rule.body, "--fontField").map((value) => [
        rule.conditions,
        value,
      ]),
    );
    expect(sizes).toEqual([
      [[], "var(--fontBody)"],
      [["@media (pointer: coarse)"], "var(--fontBodyLarge)"],
    ]);
    expect(light["--fontBodyLarge"]).toContain(" 1rem / 1.5rem ");
  });

  // An em follows each size; a length would space a tab and a headline alike.
  it("spaces the serif in em", () => {
    expect(light["--letterSpacingSerif"]).toMatch(/^-?\d*\.?\d+em$/);
  });

  // One control size. The small rung was a second answer to "how tall is a
  // control", and the two drifted on every screen that mixed them; an icon
  // button now takes --controlHeight like everything else. Asserted on the
  // whole sheet rather than on :root, so the touch arm cannot bring it back.
  it("carries no second control height", () => {
    expect(tokensCss).not.toMatch(/--control-h\b/);
  });

  // One height per pointer, and no third: a width that raised it would give a
  // mouse on a narrow window a thumb's controls.
  it("stands a control at 32px, and at 36px under a coarse pointer", () => {
    const heights = rulesIn(tokensCss).flatMap((rule) =>
      declaredValues(rule.body, "--controlHeight").map((value) => [
        rule.selector,
        rule.conditions,
        value,
      ]),
    );
    expect(heights).toEqual([
      [":root", [], "32px"],
      [":root", ["@media (pointer: coarse)"], "36px"],
    ]);
  });

  // The input's parts fit inside the height it declares with room to spare. A
  // padding that fills it to the pixel clips a line drawn a pixel taller.
  it("fits the input's parts inside its height", () => {
    // var() is resolved, because the height names the control height rather
    // than restating its value.
    const px = (name: string): number => {
      const value = light[name] ?? "";
      const alias = /^var\((--[\w-]+)\)$/.exec(value.trim());
      return alias ? px(alias[1]) : Number.parseInt(value, 10);
    };
    const line = 20;
    const edges = 2;
    expect(px("--inputPaddingY")).toBe(4);
    expect(line + 2 * px("--inputPaddingY") + edges).toBeLessThan(
      px("--inputHeight"),
    );
  });

  // Every size in the type scale reads a weight token. A spelled 400 or 700
  // here is the second spelling census/rules/type-source.census.ts refuses everywhere else,
  // and this file is the one place that gate cannot speak for.
  it("spells no weight by value in the type scale", () => {
    const spelled = Object.entries(light)
      .filter(([name]) =>
        /^--font(Body|Heading|Display|Plate|Lead|Voice|AiChip)/.test(name),
      )
      .filter(([, value]) => !value.startsWith("var(--fontWeight"))
      .map(([name, value]) => `${name}: ${value}`);
    expect(spelled, spelled.join("\n")).toEqual([]);
  });
});
