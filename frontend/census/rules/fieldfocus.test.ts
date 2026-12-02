// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { type Area, plantedFindings, srcDir, treeOf } from "../tree";
import { rule } from "./fieldfocus.census";

const area: Area = "src";
const at = (name: string) => join(srcDir, "features", name);
const SHEET = "src/features/planted.css";
const MARKUP = [
  "export const F = () => (",
  "  <>",
  '    <input className="box" />',
  '    <textarea className="area" />',
  '    <div className="frame"><input className="inner" /></div>',
  '    <div contentEditable className="editor" />',
  '    <input type="checkbox" className="tick" />',
  '    <div className="tile" />',
  "  </>",
  ");",
].join("\n");

const planted = (css: readonly string[]) => [
  { path: at("planted.tsx"), area, text: MARKUP },
  { path: at("planted.css"), area, text: css.join("\n") },
];
const findings = (css: readonly string[]) =>
  plantedFindings(rule, planted(css));
const unanswered = (line: number, selector: string) =>
  `${SHEET}:${line}: \`${selector}\` turns a text field's outline off and nothing draws one on its focus`;
const GLOW = "box-shadow: var(--focus-field);";
const RING = "outline: var(--focus-ring-forced);";

describe("a text field's focus in forced-colors mode", () => {
  it("reports a field that turns its outline off and answers focus with a glow alone", () => {
    expect(
      findings([".box { outline: none; }", `.box:focus { ${GLOW} }`]),
    ).toEqual([unanswered(1, ".box")]);
    expect(
      findings([".box { outline: 0; }", `.box:focus { ${GLOW} }`]),
    ).toEqual([unanswered(1, ".box")]);
  });

  it("passes a field whose own focus rule draws a ring token", () => {
    expect(
      findings([".box { outline: none; }", `.box:focus { ${RING} ${GLOW} }`]),
    ).toEqual([]);
    expect(
      findings([
        ".box { outline: none; }",
        ".box:focus-visible { outline: var(--focus-ring); }",
      ]),
    ).toEqual([]);
  });

  it("passes a field whose frame, named in its selector, draws the ring from within", () => {
    expect(
      findings([
        ".frame .inner { outline: none; }",
        `.frame:focus-within { ${RING} ${GLOW} }`,
      ]),
    ).toEqual([]);
  });

  it("reports a frame's ring that the field's selector does not name", () => {
    expect(
      findings([
        ".inner { outline: none; }",
        `.frame:focus-within { ${RING} }`,
      ]),
    ).toEqual([unanswered(1, ".inner")]);
  });

  it("reports a field that turns the ring off again on focus, past its own focus rule", () => {
    const css = [
      ".box { outline: none; }",
      `.box:focus { ${RING} }`,
      ".frame > .box:focus { outline: none; }",
    ];
    expect(findings(css)).toEqual([unanswered(3, ".frame > .box:focus")]);
    expect(findings([...css, `.frame:focus-within { ${RING} }`])).toEqual([]);
  });

  it("reports a ring that ties the rule turning it off and comes first", () => {
    expect(
      findings([`.box:focus { ${RING} }`, ".box:focus { outline: none; }"]),
    ).toEqual([unanswered(2, ".box:focus")]);
  });

  it("counts a ring under a condition only where the field's rule holds it too", () => {
    expect(
      findings([
        ".box { outline: none; }",
        `@media (pointer: coarse) { .box:focus { ${RING} } }`,
      ]),
    ).toEqual([unanswered(1, ".box")]);
    expect(
      findings([
        ".box { outline: none; }",
        `@media (forced-colors: active) { .box:focus { ${RING} } }`,
      ]),
    ).toEqual([]);
  });

  it("reads each selector of a list as its own field", () => {
    expect(
      findings([
        ".row input, .row textarea { outline: 0; }",
        `.row textarea:focus { ${RING} }`,
      ]),
    ).toEqual([unanswered(1, ".row input")]);
  });

  it("reads a field by its element and by an editable box, and passes other boxes", () => {
    expect(
      findings([
        ".row textarea { outline: 0; }",
        ".editor { outline-style: none; }",
        ".tick { outline: none; }",
        ".tile { outline: none; }",
      ]),
    ).toEqual([unanswered(1, ".row textarea"), unanswered(2, ".editor")]);
  });

  it("answers an important rule that turns the outline off only with an important ring", () => {
    const off = ".box { outline: none !important; }";
    expect(findings([off, `.box:focus { ${RING} }`])).toEqual([
      unanswered(1, ".box"),
    ]);
    expect(
      findings([
        off,
        ".box:focus { outline: var(--focus-ring-forced) !important; }",
      ]),
    ).toEqual([]);
  });

  it("counts no ring under a query that negates or widens forced colors", () => {
    for (const query of [
      "not (forced-colors: active)",
      "(forced-colors: active), print",
      "(forced-colors: active) and (pointer: coarse)",
    ]) {
      expect(
        findings([
          ".box { outline: none; }",
          `@media ${query} { .box:focus { ${RING} } }`,
        ]),
      ).toEqual([unanswered(1, ".box")]);
    }
  });

  it("reads every spelling that leaves the outline off", () => {
    const spellings = [
      "outline: 0 none;",
      "outline: none transparent;",
      "outline: 0 solid;",
      "outline: 2px;",
      "outline: NONE;",
      "outline-width: 0rem;",
      "outline-style: none;",
      "outline: initial;",
      "outline: unset;",
      "all: unset;",
    ];
    for (const spelling of spellings) {
      expect(findings([`.box { ${spelling} }`])).toEqual([
        unanswered(1, ".box"),
      ]);
    }
  });

  it("passes a frame lit by a focus `:has()` on the field, and not on another box", () => {
    const off = ".frame .inner { outline: none; }";
    expect(findings([off, `.frame:has(.inner:focus) { ${RING} }`])).toEqual([]);
    expect(findings([off, `.frame:has(.tile:focus) { ${RING} }`])).toEqual([
      unanswered(1, ".frame .inner"),
    ]);
  });

  it("matches a ring on a compound the field's own box carries", () => {
    expect(
      findings(["input.box { outline: none; }", `.box:focus { ${RING} }`]),
    ).toEqual([]);
    expect(
      findings([".box { outline: none; }", `input.box:focus { ${RING} }`]),
    ).toEqual([]);
    expect(
      findings([".box { outline: none; }", `.box.tile:focus { ${RING} }`]),
    ).toEqual([unanswered(1, ".box")]);
  });

  it("reads a field by its attribute, through `:not()`, and in a rule for every box", () => {
    expect(
      findings([
        "[contenteditable] { outline: none; }",
        '[role="textbox"] { outline: none; }',
        'input:not([type="checkbox"]) { outline: none; }',
        "*:focus { outline: none; }",
        ":focus { outline: none; }",
        '[contenteditable="false"] { outline: none; }',
      ]),
    ).toEqual([
      unanswered(1, "[contenteditable]"),
      unanswered(2, '[role="textbox"]'),
      unanswered(3, 'input:not([type="checkbox"])'),
      unanswered(4, "*:focus"),
      unanswered(5, ":focus"),
    ]);
  });

  it("takes a ring token with a fallback, or the outline written as longhands", () => {
    const off = ".box { outline: none; }";
    expect(
      findings([
        off,
        ".box:focus { outline: var(--focus-ring-forced, 2px solid transparent); }",
      ]),
    ).toEqual([]);
    expect(
      findings([
        off,
        ".box:focus { outline-style: solid; outline-width: 2px; outline-color: transparent; }",
      ]),
    ).toEqual([]);
    expect(
      findings([off, ".box:focus { outline-style: solid; outline-width: 0; }"]),
    ).toEqual([unanswered(1, ".box"), unanswered(2, ".box:focus")]);
  });

  it("takes an element in the ring only where the markup writes the field class on it", () => {
    const off = ".area { outline: none; }";
    expect(findings([off, `select:focus { ${RING} }`])).toEqual([
      unanswered(1, ".area"),
    ]);
    expect(findings([off, `textarea:focus { ${RING} }`])).toEqual([]);
  });

  it("tries every ancestor a descendant step may land on", () => {
    expect(
      findings([
        ".a > .b .x .b .box { outline: none; }",
        ".a > .b .box:focus { outline: var(--focus-ring-forced) !important; }",
      ]),
    ).toEqual([]);
  });

  it("reads no off rule that holds only while the field is unfocused", () => {
    expect(
      findings([
        ".box:not(:focus) { outline: none; }",
        ".area:focus:not(:focus-visible) { outline: none; }",
      ]),
    ).toEqual([]);
  });

  it("keeps an important longhand against a later normal one in the same rule", () => {
    const off = ".box { outline: none !important; outline: 2px solid; }";
    expect(findings([off, `.box:focus { ${RING} }`])).toEqual([
      unanswered(1, ".box"),
    ]);
    expect(
      findings([
        ".box { outline: none; }",
        ".box:focus { outline: var(--focus-ring-forced) !important; outline: none; }",
      ]),
    ).toEqual([]);
  });

  it("reads only the whole editable attribute name, and the whole textbox role", () => {
    expect(
      findings([
        "[contenteditable-x] { outline: none; }",
        "[data-contenteditable] { outline: none; }",
        '[role="textboxish"] { outline: none; }',
        '[contenteditable="plaintext-only"] { outline: none; }',
      ]),
    ).toEqual([unanswered(4, '[contenteditable="plaintext-only"]')]);
  });

  it("reads a revert as unknown and drops a declaration the browser refuses", () => {
    for (const spelling of [
      "outline: revert;",
      "outline: revert-layer;",
      "outline-style: revert;",
      "all: revert;",
      "all: revert-layer;",
      "outline-style: hidden;",
      "outline: 1px hidden;",
    ]) {
      expect(findings([`.box { ${spelling} }`])).toEqual([]);
    }
    expect(
      findings([".box { outline: none; outline-style: hidden; }"]),
    ).toEqual([unanswered(1, ".box")]);
    expect(
      findings([".box { outline: none; }", ".box:focus { outline: revert; }"]),
    ).toEqual([unanswered(1, ".box")]);
  });

  it("reads an attribute value whole, with spaces around its operator", () => {
    expect(
      findings([
        '[contenteditable = "false"] { outline: none; }',
        '[contenteditable = "true"] { outline: none; }',
        "[role = 'textbox' i] { outline: none; }",
      ]),
    ).toEqual([
      unanswered(2, '[contenteditable = "true"]'),
      unanswered(3, "[role = 'textbox' i]"),
    ]);
  });

  it("reads an editable attribute on the subject and in its :is() or :where(), not inside :has()", () => {
    expect(
      findings([
        ".tile:has([contenteditable]) { outline: none; }",
        '.tile:has(:is([role="textbox"])) { outline: none; }',
      ]),
    ).toEqual([]);
    expect(
      findings([".tile:is([contenteditable]) { outline: none; }"]),
    ).toEqual([unanswered(1, ".tile[contenteditable]")]);
    expect(
      findings(['.tile:where([role="textbox"]) { outline: none; }']),
    ).toEqual([unanswered(1, '.tile[role="textbox"]')]);
  });

  it("reads a focus anywhere in a :not() list as an unfocused-only rule", () => {
    expect(
      findings([
        ".box:not(:focus, :hover) { outline: none; }",
        ".area:not(.tile, :focus-visible) { outline: none; }",
        ".box:not(:is(:hover, :focus)) { outline: none; }",
        ".area:not(:where(:focus-visible)) { outline: none; }",
      ]),
    ).toEqual([]);
    expect(
      findings([".box:not(:is(:focus:hover)) { outline: none; }"]),
    ).toEqual([unanswered(1, ".box:not(:is(:focus:hover))")]);
  });

  it("reads an ancestor's :not(:focus-within) as an unfocused-only rule", () => {
    expect(
      findings([
        ".frame:not(:focus-within) .inner { outline: none; }",
        ".frame:not(:is(:focus-within)) > .inner { outline: none; }",
        ".frame:not(:focus-within) .tile + .box { outline: none; }",
      ]),
    ).toEqual([]);
    expect(
      findings([
        ".frame:not(:focus) .inner { outline: none; }",
        ".frame:not(:focus-within) + .box { outline: none; }",
      ]),
    ).toEqual([
      unanswered(1, ".frame:not(:focus) .inner"),
      unanswered(2, ".frame:not(:focus-within) + .box"),
    ]);
  });

  it("takes :root as a box no text field is", () => {
    expect(findings([":root { outline: none; }"])).toEqual([]);
    expect(findings([":hover { outline: none; }"])).toEqual([
      unanswered(1, ":hover"),
    ]);
  });

  it("relates a ring scoped to an enabled field to the field's off rule", () => {
    const off = ".box { outline: none; }";
    expect(findings([off, `.box:focus:not(:disabled) { ${RING} }`])).toEqual(
      [],
    );
    expect(findings([off, `.box:focus:enabled { ${RING} }`])).toEqual([]);
    expect(findings([off, `input:focus:enabled { ${RING} }`])).toEqual([]);
    expect(
      findings([
        ".editor { outline: none; }",
        `.editor:focus:enabled { ${RING} }`,
      ]),
    ).toEqual([unanswered(1, ".editor")]);
    expect(findings([off, `.box:focus:not(.tile) { ${RING} }`])).toEqual([
      unanswered(1, ".box"),
    ]);
  });

  it("weighs each outline longhand's importance on its own", () => {
    expect(
      findings([
        ".box { outline-style: none !important; }",
        ".box:focus { outline-style: solid !important; outline-width: 2px; }",
      ]),
    ).toEqual([]);
    expect(
      findings([
        ".box { outline-width: 0 !important; }",
        ".box:focus { outline-style: solid; outline-width: 2px !important; }",
      ]),
    ).toEqual([]);
    expect(
      findings([
        ".box { outline-width: 0 !important; }",
        ".box:focus { outline-style: solid !important; outline-width: 2px; }",
      ]),
    ).toEqual([unanswered(1, ".box")]);
  });

  it("fails its floor on a tree with too few fields to read", () => {
    const tree = treeOf(planted([".box { outline: none; }"]));
    expect(rule.floors?.(rule.corpus(tree), tree)).toEqual([
      "fewer than 5 text fields that turn their outline off were read",
    ]);
  });
});
