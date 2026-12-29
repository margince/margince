// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir } from "../tree";
import { findingsIn, heightsIn, rule } from "./controlheight.census";

// Each case is a shape the tree writes, and the one it must not report.
describe("what a second height looks like", () => {
  const corpus = new Set(["thing", "field"]);
  const found = (css: string) =>
    findingsIn("probe.css", css, corpus).map((one) => one.says);

  it("reads a fixed height, a floor, and their logical spellings", () => {
    expect(found(".thing { height: 26px; }")).toEqual(["height:26px"]);
    expect(found(".thing { min-height: 44px; }")).toEqual(["min-height:44px"]);
    expect(found(".thing { block-size: 2rem; }")).toEqual(["block-size:2rem"]);
    expect(found(".thing { min-block-size: var(--space-6); }")).toEqual([
      "min-block-size:var(--space-6)",
    ]);
  });

  it("passes the token itself, in any of the four spellings", () => {
    expect(found(".thing { min-block-size: var(--controlHeight); }")).toEqual(
      [],
    );
    expect(found(".thing { height: var(--controlHeight); }")).toEqual([]);
  });

  it("passes a token declared as the height, and no other token", () => {
    const heights = heightsIn(
      ":root { --controlHeight: 32px; --inputHeight: var(--controlHeight); --headH: 56px; }",
    );
    const says = (css: string) =>
      findingsIn("probe.css", css, corpus, heights).map((one) => one.says);
    expect(says(".thing { min-block-size: var(--inputHeight); }")).toEqual([]);
    expect(says(".thing { min-block-size: var(--headH); }")).toEqual([
      "min-block-size:var(--headH)",
    ]);
  });

  it("trusts a token only where every declaration of it is the height", () => {
    const heights = heightsIn(
      ":root { --controlHeight: 32px; --inputHeight: var(--controlHeight); }\n" +
        "@media (pointer: coarse) { :root { --inputHeight: 40px; } }",
    );
    expect(
      findingsIn(
        "probe.css",
        ".thing { min-block-size: var(--inputHeight); }",
        corpus,
        heights,
      ).map((one) => one.says),
    ).toEqual(["min-block-size:var(--inputHeight)"]);
  });

  it("reads a rule the element itself selects", () => {
    expect(found(".bar button { height: 26px; }")).toEqual(["height:26px"]);
  });

  it("reads a rule through any one of its :is() alternatives", () => {
    expect(found(":is(.thing, .other) { height: 26px; }")).toEqual([
      "height:26px",
    ]);
    expect(found(".bar :where(.other, button) { height: 26px; }")).toEqual([
      "height:26px",
    ]);
  });

  it("reads a height inside a breakpoint, which is where a second one hides", () => {
    expect(
      found("@media (max-width: 700px) { .thing { min-height: 48px; } }"),
    ).toEqual(["min-height:48px"]);
  });

  // The register answers a class by name. Under a thumb it answers one rule, so
  // no class already in it can take a floor of its own.
  it("reads every floor under a coarse pointer, and keys it by its selector alone", () => {
    const touch = (css: string) =>
      findingsIn("probe.css", `@media (pointer: coarse) { ${css} }`, corpus);
    const floor = "min-block-size: max(var(--controlHeight), 44px);";
    expect(touch(`.thing { ${floor} }`)).toMatchObject([
      {
        says: "min-block-size:max(var(--controlHeight), 44px)",
        keys: [".thing"],
      },
    ]);
    expect(touch(`.plate { min-height: 44px; }`)).toHaveLength(1);
    expect(touch(".thing { min-height: var(--controlHeight); }")).toEqual([]);
    expect(
      findingsIn(
        "probe.css",
        "@media (max-width: 700px) and (pointer: coarse) { .plate { height: 40px; } }",
        corpus,
      ),
    ).toHaveLength(1);
  });

  it("reads a height a thumb gets through a property the sheet sizes a box by", () => {
    const sheet = (value: string) =>
      ".mark { --hit: 24px; block-size: var(--hit); }\n" +
      `@media (pointer: coarse) { .mark { --hit: ${value}; --gap: 44px; } }`;
    expect(found(sheet("44px"))).toEqual(["--hit:44px"]);
    expect(found(sheet("var(--controlHeight)"))).toEqual([]);
  });

  it("reads a pointer that cannot hover as a thumb", () => {
    expect(
      found("@media (hover: none) { .plate { min-height: 44px; } }"),
    ).toEqual(["min-height:44px"]);
    expect(
      found("@media (any-hover: none) { .plate { min-height: 44px; } }"),
    ).toEqual([]);
  });

  it("passes a value that asks for no height", () => {
    expect(found(".thing { height: auto; min-block-size: 0; }")).toEqual([]);
    expect(found(".thing { block-size: 100%; }")).toEqual([]);
    expect(
      found(".thing { height: auto !important; min-height: 0rem; }"),
    ).toEqual([]);
    expect(found(".thing { height: 0; }")).toEqual(["height:0"]);
  });

  it("passes a touch layer, which draws nothing", () => {
    expect(
      found(
        "@media (pointer: coarse) { .thing::before { block-size: 44px; } }",
      ),
    ).toEqual([]);
  });

  it("reads a sheet that sets the token itself, and lets tokens.css set it", () => {
    const css = ".plate { --controlHeight: 44px; }";
    expect(found(css)).toEqual(["--controlHeight:44px"]);
    expect(
      findingsIn(
        "src/design-system/tokens.css",
        ":root { --controlHeight: 36px; }",
        corpus,
      ),
    ).toEqual([]);
  });

  it("files a rule against what it selects, not what it descends from", () => {
    // `.thing .mark` draws the mark, not the control around it.
    expect(found(".thing .mark { height: 14px; }")).toEqual([]);
    // And the class a `:not()` excuses is not the subject either.
    expect(found(".bar button:not(.field) { min-height: 44px; }")).toEqual([
      "min-height:44px",
    ]);
  });

  it("reads neither a ceiling nor a line", () => {
    expect(found(".thing { max-height: 60px; line-height: 20px; }")).toEqual(
      [],
    );
  });

  it("says nothing about a box nobody presses", () => {
    expect(found(".plate { height: 26px; }")).toEqual([]);
  });

  it("names the class and the selector, so ACCEPTED can be keyed by either", () => {
    const [one] = findingsIn(
      "probe.css",
      ".bar .thing { height: 26px; }",
      corpus,
    );
    expect(one.keys).toEqual(["thing", ".bar .thing"]);
  });
});

describe("the controlheight rule", () => {
  it("reports a planted second height through its own corpus and across", () => {
    const findings = plantedFindings(rule, [
      {
        path: join(srcDir, "features", "p.css"),
        area: "src",
        text: ".chip-go { cursor: pointer; height: 26px; }\n",
      },
    ]);
    expect(findings[0]).toBe("src/features/p.css:1 .chip-go — height:26px");
  });

  it("answers a field's height by its selector, so a new one is reported", () => {
    const findings = plantedFindings(rule, [
      {
        path: join(srcDir, "features", "p.css"),
        area: "src",
        text:
          ".input { cursor: pointer; }\n" +
          ".settingrow-control .input { min-block-size: 40px; }\n",
      },
    ]);
    expect(findings).toContain(
      "src/features/p.css:2 .settingrow-control .input — min-block-size:40px",
    );
  });
});
