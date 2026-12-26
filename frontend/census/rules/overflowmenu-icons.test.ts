// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir, treeOf } from "../tree";
import {
  glyphsInMenus,
  MENU,
  menuTags,
  readMenus,
  rule,
  unstatedAgainst,
} from "./overflowmenu-icons.census";

// A planted tree holds none of the files the ledgers name, so their lines about
// stale entries are the ledgers' business, not the planted case's.
const ownFindings = (findings: readonly string[]) =>
  findings.filter(
    (finding) =>
      !finding.startsWith("ACCEPTED") && !finding.startsWith("WORDS_ONLY"),
  );

describe("a glyph drawn by hand inside an overflow menu", () => {
  it("names a menu the design system still exports", () => {
    // The subject, read off its owner. A rename the gate does not follow leaves
    // the census matching a tag nothing writes.
    const owner = readFileSync(
      join(srcDir, "design-system", "overflowmenu.tsx"),
      "utf8",
    );
    expect(
      new RegExp(`export function ${MENU}\\b`).test(owner),
      `${MENU} is not exported from design-system/overflowmenu.tsx — this gate watches a component that no longer exists`,
    ).toBe(true);
  });

  it("can see a glyph that is really there", () => {
    // The positive case, on planted source: the tree must not hold any of these
    // shapes, so nothing real can exercise them.
    const found = (markup: string) =>
      glyphsInMenus(
        "fixture.tsx",
        `import { Mail } from "../design-system/icons";\nimport * as Icons from "../design-system/icons";\nexport const F = () => (${markup});\n`,
      ).map((finding) => finding.why);

    expect(found(`<${MENU}><Button><Mail />Write</Button></${MENU}>`)).toEqual([
      "`Mail` is a glyph from design-system/icons",
    ]);
    expect(
      found(`<${MENU}><Button><Icons.Mail />Write</Button></${MENU}>`),
    ).toEqual(["`Icons.Mail` is a glyph from design-system/icons"]);
    expect(found(`<${MENU}><Button><svg /> Write</Button></${MENU}>`)).toEqual([
      "an `<svg>` is drawn here",
    ]);
    expect(
      found(`<${MENU}><Button><WriteIcon /> Write</Button></${MENU}>`),
    ).toEqual(["`WriteIcon` is named as a glyph"]);
    // Nested to any depth, which is where glyphs sit: an item is a Button and the
    // glyph is inside it.
    expect(
      found(`<${MENU}>{ok ? <span><em><Mail /></em></span> : null}</${MENU}>`),
    ).toEqual(["`Mail` is a glyph from design-system/icons"]);
    // An item of words only is not a finding, nor is a glyph from its key.
    expect(found(`<${MENU}><Button>Write</Button></${MENU}>`)).toEqual([]);
    expect(
      found(
        `<${MENU} glyphs="action"><Button action="writeEmail">Write</Button></${MENU}>`,
      ),
    ).toEqual([]);
    // Nor is a glyph outside the menu, where the header's icon-only verbs and
    // the menu's own trigger live.
    expect(
      found(`<div><Mail /><${MENU}><Button>Write</Button></${MENU}></div>`),
    ).toEqual([]);
  });
});

describe("a component that renders its children into an overflow menu", () => {
  const wrappersOf = (text: string) =>
    [...menuTags([{ path: "fixture.tsx", text }])].filter(
      (tag) => tag !== MENU,
    );

  it("is read off the design system's own source", () => {
    const path = join(srcDir, "design-system", "projectlinks.tsx");
    expect(menuTags([{ path, text: readFileSync(path, "utf8") }])).toContain(
      "RemoveLinkMenu",
    );
  });

  it("is found by every way a component hands its children on", () => {
    expect(
      wrappersOf(
        `export function A({ children }) { return <${MENU} label="a">{children}<Button>Go</Button></${MENU}>; }
         export const B = (props) => <${MENU}><div>{props.children}</div></${MENU}>;
         export const C = ({ children: items }) => <${MENU}>{items}</${MENU}>;
         export const D = ({ children }) => <A>{children}</A>;`,
      ),
    ).toEqual(["A", "B", "C", "D"]);
  });

  it("is not a component that keeps its children out of the menu", () => {
    expect(
      wrappersOf(
        `export const A = ({ children }) => <div>{children}<${MENU}><Button>Go</Button></${MENU}></div>;
         export const B = ({ children }) => <${MENU} label={children}><Button>Go</Button></${MENU}>;`,
      ),
    ).toEqual([]);
  });
});

describe("the overflowmenu-icons rule", () => {
  it("reports a planted glyph through its own corpus and walk", () => {
    const path = join(srcDir, "features", "planted.tsx");
    const text = `import { Mail } from "../design-system/icons";\nexport const F = () => <${MENU} glyphs="action"><Mail /></${MENU}>;\n`;
    expect(
      ownFindings(plantedFindings(rule, [{ path, area: "src", text }])),
    ).toEqual([
      "src/features/planted.tsx:2: `Mail` is a glyph from design-system/icons",
    ]);
  });

  it("reports a glyph handed to a wrapper written in another file", () => {
    const wrapper = join(srcDir, "design-system", "plantedmenu.tsx");
    const screen = join(srcDir, "features", "planted.tsx");
    expect(
      ownFindings(
        plantedFindings(rule, [
          {
            path: wrapper,
            area: "src",
            text: `export function PlantedMenu({ children }) {\n  return <${MENU} glyphs="action">{children}<Button action="remove">Remove</Button></${MENU}>;\n}\n`,
          },
          {
            path: screen,
            area: "src",
            text: `import { Mail } from "../design-system/icons";\nexport const F = () => (\n  <PlantedMenu><Button><Mail />Write</Button></PlantedMenu>\n);\n`,
          },
        ]),
      ),
    ).toEqual([
      "src/features/planted.tsx:3: `Mail` is a glyph from design-system/icons",
    ]);
  });
});

describe("the menu prefilter", () => {
  it("reads a glyph in a menu, whose tag no escape can spell", () => {
    expect(
      ownFindings(
        plantedFindings(rule, [
          {
            path: join(srcDir, "features", "plant", "a.tsx"),
            area: "src",
            text: 'import { Trash2 } from "../design-system/icons";\nexport const A = () => <OverflowMenu glyphs="action"><Trash2 /></OverflowMenu>;\n',
          },
        ]),
      ),
    ).toHaveLength(1);
  });
});

describe("what a menu states about its rows' glyphs", () => {
  const read = (markup: string) =>
    readMenus("fixture.tsx", `export const F = () => (${markup});\n`);
  const whys = (markup: string) =>
    read(markup).findings.map((finding) => finding.why);

  it("refuses a row with no key in a menu of glyphs", () => {
    expect(
      whys(
        `<${MENU} glyphs="action"><MenuGroup><Button action="share">Share</Button>{ok && <Button>Merge</Button>}</MenuGroup></${MENU}>`,
      ),
    ).toEqual(["a row of a menu that draws glyphs names no `action=`"]);
    // An AI verb's ✦ is its glyph, drawn by the variant.
    expect(
      whys(
        `<${MENU} glyphs={"action"}><Button variant="aiQuiet">Summarise</Button></${MENU}>`,
      ),
    ).toEqual([]);
  });

  it("refuses a keyed row in a menu that draws none, stated or not", () => {
    const mixed =
      'a row names `action=` in a menu that draws no glyphs; state `glyphs="action"` and key every row';
    expect(
      whys(
        `<${MENU} glyphs="none"><Button action="share">Share</Button></${MENU}>`,
      ),
    ).toEqual([mixed]);
    expect(
      whys(
        `<${MENU}><Button action="share">Share</Button><Button>Merge</Button></${MENU}>`,
      ),
    ).toEqual([mixed]);
  });

  it("counts the menus that state nothing, and the word-only ones by line", () => {
    const reading = read(
      `<div><${MENU} label="a"><Button>A</Button></${MENU}>\n<${MENU} glyphs="none"><Button>B</Button></${MENU}>\n<${MENU} glyphs={mode}><Button>C</Button></${MENU}></div>`,
    );
    expect(reading).toMatchObject({ unstated: 1, wordsOnly: [2], menus: 3 });
  });

  it("judges a nested menu as its own", () => {
    expect(
      whys(
        `<${MENU} glyphs="action"><Button action="edit">Edit</Button><${MENU}><Button>Plain</Button></${MENU}></${MENU}>`,
      ),
    ).toEqual([]);
  });
});

describe("the ledger of menus that state no glyphs yet", () => {
  it("fails a file past its count, and a count the file has fallen under", () => {
    const accepted = new Map([
      ["src/a.tsx", 1],
      ["src/b.tsx", 2],
      ["src/gone.tsx", 1],
    ]);
    const found = new Map([
      ["src/a.tsx", 2],
      ["src/b.tsx", 2],
      ["src/new.tsx", 1],
    ]);
    expect(unstatedAgainst(found, accepted)).toEqual([
      `src/a.tsx: 2 <${MENU}> state no glyphs= where ACCEPTED allows 1`,
      "ACCEPTED allows 1 menus with no glyphs= in src/gone.tsx, which now has 0; lower the count or delete the line",
      `src/new.tsx: 1 <${MENU}> state no glyphs= where ACCEPTED allows 0`,
    ]);
  });

  it("is applied by the rule to a planted file it does not name", () => {
    const path = join(srcDir, "features", "planted.tsx");
    const text = `export const F = () => <${MENU} label="x"><Button>Go</Button></${MENU}>;\n<${MENU} glyphs="none" />;\n`;
    expect(
      ownFindings(plantedFindings(rule, [{ path, area: "src", text }])),
    ).toEqual([
      'src/features/planted.tsx:2: glyphs="none" is for a pick list or a list of places; name the file in WORDS_ONLY with why',
      `src/features/planted.tsx: 1 <${MENU}> state no glyphs= where ACCEPTED allows 0`,
    ]);
  });

  it("leaves a test's menu out of the count", () => {
    const path = join(srcDir, "features", "planted.test.tsx");
    const text = `export const F = () => <${MENU} label="x"><Button>Go</Button></${MENU}>;\n`;
    expect(
      ownFindings(plantedFindings(rule, [{ path, area: "src", text }])),
    ).toEqual([]);
  });

  it("calls a census that reads too few menus dark", () => {
    const tree = treeOf([
      {
        path: join(srcDir, "features", "planted.tsx"),
        area: "src",
        text: `export const F = () => <${MENU} glyphs="action" />;\n`,
      },
    ]);
    expect(rule.floors?.(rule.corpus(tree), tree)).toContain(
      `only 1 <${MENU}> were read outside the tests, under the floor of 60: the detector is dark`,
    );
  });
});
