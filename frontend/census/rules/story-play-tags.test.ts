// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { srcDir, treeOf } from "../tree";
import {
  playCensus,
  playFindings,
  readWaivers,
  rule,
  scannedPlays,
  tagOf,
} from "./story-play-tags.census";

const KEY = "frontend/src/planted/card.stories.tsx";
const META = 'export default { title: "Planted" };\n';

const plantedTree = (
  files: Record<string, string>,
  dir = join(srcDir, "planted"),
) =>
  treeOf(
    Object.entries(files).map(([name, text]) => ({
      path: join(dir, name),
      area: "src" as const,
      text,
    })),
  );

/** The rule's findings over planted story files, the waiver text applied. */
function planted(text: string, waivers = "", dir?: string): string[] {
  const tree = plantedTree({ "card.stories.tsx": text }, dir);
  return playFindings(playCensus(rule.corpus(tree), tree), waivers);
}

const story = (play: string) =>
  `${META}export const Open = { play: async () => {\n${play}\n  await Promise.resolve();\n} };\n`;

describe("a play's first line", () => {
  it("fails a play that opens with no tag and is on no waiver line", () => {
    const [finding] = planted(story("  // Opens the menu."));
    expect(finding).toMatch(
      new RegExp(
        `^${KEY}#Open \\(.*card\\.stories\\.tsx:2\\): make the play's first body line`,
      ),
    );
  });

  it("passes an untagged play its waiver line names", () => {
    expect(planted(story(""), `${KEY}#Open\n`)).toEqual([]);
  });

  it("passes a browser tag, with and without a detail", () => {
    expect(planted(story("  // browser: layout"))).toEqual([]);
    expect(
      planted(story("  // browser: keys, Escape closes the menu")),
    ).toEqual([]);
  });

  it("passes a state tag", () => {
    expect(
      planted(story("  // state: the open menu is internal state no arg sets")),
    ).toEqual([]);
  });

  it("reads a tag on the brace's own line", () => {
    const text = `${META}export const Open = { play: async () => { // browser: drag\n} };\n`;
    expect(planted(text)).toEqual([]);
  });

  it("fails an unknown behavior and a misspelled keyword, waived or not", () => {
    const waiver = `${KEY}#Open\n`;
    expect(planted(story("  // browser: hover"), waiver)).toEqual([
      expect.stringMatching(
        /card\.stories\.tsx:2: the play's first line names no browser behavior/,
      ),
    ]);
    expect(planted(story("  // brwser: keys"), waiver)).toEqual([
      expect.stringMatching(/the play's first line is no tag/),
    ]);
  });

  it("fails a state tag with no reason", () => {
    expect(planted(story("  // state:"))).toEqual([
      expect.stringMatching(/the play's first line says no state/),
    ]);
    expect(planted(story("  // state:    "))).toHaveLength(1);
  });

  it("counts a block comment or a comment after code as no tag", () => {
    expect(tagOf(undefined)).toBe("untagged");
    expect(planted(story("  /* browser: layout */"))).toHaveLength(1);
    const late = `${META}export const Open = { play: async () => {\n  await 0;\n  // browser: layout\n} };\n`;
    expect(planted(late)).toHaveLength(1);
  });

  it("takes a plain comment shaped like a marker, colon and no space, as untagged", () => {
    expect(tagOf("// contract-fetch:allow a fixture")).toBe("untagged");
  });

  it("counts a play with an expression body as untagged, since it has no line to tag", () => {
    expect(
      planted(
        `${META}export const Open = { play: async () => Promise.resolve() };\n`,
      ),
    ).toHaveLength(1);
  });
});

describe("the waiver list", () => {
  const tagged = story("  // browser: layout");

  it("fails a waiver whose play is tagged now", () => {
    expect(planted(tagged, `${KEY}#Open\n`)).toEqual([
      `census/story-play-tags-waivers.txt:1 ${KEY}#Open: its play is tagged now, so remove the waiver line`,
    ]);
  });

  it("fails a waiver whose story is gone or has no play", () => {
    expect(planted(tagged, `${KEY}#Gone\n`)).toEqual([
      `census/story-play-tags-waivers.txt:1 ${KEY}#Gone: it has no play now, so remove the waiver line`,
    ]);
    expect(
      planted(`${META}export const Open = {};\n`, `${KEY}#Open\n`),
    ).toHaveLength(1);
  });

  it("fails a duplicate, an unsorted list and a line in another shape", () => {
    expect(
      readWaivers("# head\na.stories.tsx#A\na.stories.tsx#A\n").problems,
    ).toEqual([
      "census/story-play-tags-waivers.txt:3 lists a.stories.tsx#A a second time: remove the line",
    ]);
    expect(readWaivers("a.stories.tsx#B\na.stories.tsx#A\n").problems).toEqual([
      "census/story-play-tags-waivers.txt:2 a.stories.tsx#A is out of order: keep the list sorted",
    ]);
    expect(readWaivers("a.stories.tsx Open\n").problems).toHaveLength(1);
  });
});

describe("the plays the rule follows", () => {
  const untaggedIn = (text: string) =>
    planted(text)
      .filter((finding) => finding.includes("make the play's first body line"))
      .map((finding) => finding.split(" ")[0]);

  it("reads a method, a function value and a shorthand name", () => {
    expect(
      untaggedIn(`${META}const play = async () => {};
export const Method = { async play() {} };
export const Fn = { play: async function () {} };
export const Short = { play };
`),
    ).toEqual([`${KEY}#Method`, `${KEY}#Fn`, `${KEY}#Short`]);
  });

  it("follows a name to a const or a function declaration, and a tag there serves every story", () => {
    const text = `${META}const open = async () => {\n  // browser: keys\n};
async function close() {}
export const A = { play: open };
export const B = { play: open };
export const C = { play: close };
`;
    expect(untaggedIn(text)).toEqual([`${KEY}#C`]);
  });

  it("follows a spread, another story's play and a meta's play", () => {
    const text = `export default { title: "Planted", play: async () => {} };
const Base = { args: {}, play: async () => {\n  // browser: layout\n} };
export const Spread = { ...Base };
export const Borrowed = { play: Base.play };
export const Overridden = { ...Base, play: async () => {} };
export const FromMeta = {};
export const NoPlay = { ...Base, play: undefined };
`;
    expect(untaggedIn(text)).toEqual([`${KEY}#Overridden`, `${KEY}#FromMeta`]);
  });

  it("follows a factory of plays and a factory of stories", () => {
    const text = `${META}const opens = (title: string) => async () => {\n  // state: \${title} opens only on a click\n};
function storyOf() {\n  return { play: async () => {} };\n}
export const Opened = { play: opens("Merge") };
export const Built = storyOf();
`;
    expect(untaggedIn(text)).toEqual([`${KEY}#Built`]);
  });

  it("follows an export by another name, a computed key and the meta's excludeStories", () => {
    const text = `export default { title: "Planted", excludeStories: ["helper"] };
const Inner = { ["play"]: async () => {} };
export const helper = { play: async () => {} };
export { Inner as Renamed };
`;
    const found = untaggedIn(text);
    expect(found).toContain(`${KEY}#Renamed`);
    expect(found.some((key) => key.endsWith("#helper"))).toBe(false);
  });

  describe("across modules", () => {
    let dir = "";
    afterEach(() => rmSync(dir, { recursive: true, force: true }));

    it("follows an import to the module that writes the play", () => {
      dir = mkdtempSync(join(tmpdir(), "story-play-tags-"));
      const kit = "export async function openView() {}\n";
      writeFileSync(join(dir, "kit.ts"), kit);
      const text = `import { openView } from "./kit";\n${META}export const Open = { play: openView };\n`;
      writeFileSync(join(dir, "card.stories.tsx"), text);
      const tree = treeOf([
        { path: join(dir, "kit.ts"), area: "src", text: kit },
        { path: join(dir, "card.stories.tsx"), area: "src", text },
      ]);
      const [finding] = playFindings(playCensus(rule.corpus(tree), tree), "");
      expect(finding).toMatch(/#Open \(.*kit\.ts:1\)/);
    });
  });
});

describe("the plays the rule reports it cannot follow", () => {
  it("fails a play a factory's caller fills in", () => {
    const text = `${META}function storyOf(play: () => Promise<void>) {\n  return { play };\n}
export const Built = storyOf(async () => {});
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /#Built .*its play is a parameter, which each caller fills/,
      ),
    ]);
  });

  it("fails a call whose function returns more than one value", () => {
    const text = `${META}const pick = (a: boolean) => {\n  if (a) return async () => {};\n  return async () => {};\n};
export const Picked = { play: pick(true) };
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(/#Picked .*a call that returns no one function/),
    ]);
  });

  it("fails a play no story reaches, and one assigned after its story", () => {
    const text = `${META}const loose = { play: async () => {} };
export const Late = () => null;
Late.play = async () => {};
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(/card\.stories\.tsx:2: no story reaches this play/),
      expect.stringMatching(
        /card\.stories\.tsx:4: a play assigned after its story/,
      ),
    ]);
  });

  // The shapes it cannot see at all. One is a spread of an untraced value
  // typed any. Another is a meta imported from another module. The last is a
  // play under a computed key that is no literal.
  it("sees no play through the shapes it cannot read", () => {
    const text = `import meta from "./meta";\nexport default meta;
const key = "play";
export const FromAny = { ...(JSON.parse("{}") as any) };
export const Computed = { [key]: async () => {} };
`;
    const tree = plantedTree({ "card.stories.tsx": text });
    const census = playCensus(rule.corpus(tree), tree);
    expect(census.stories.map(({ play }) => play.kind)).toEqual([
      "none",
      "none",
    ]);
  });
});

describe("the floor", () => {
  it("counts the plays written in code, and none in a comment", () => {
    expect(
      scannedPlays(
        "// play: no\n/* play: no */\nconst s = { play: a, play() {} };\n",
      ),
    ).toBe(2);
  });

  it("fails when a scan sees more plays than the AST walk", () => {
    const tree = plantedTree({
      "card.stories.tsx": `${META}export const T = \`play: \${1}\`;\n`,
    });
    expect(rule.floors?.(rule.corpus(tree), tree)).toEqual([
      "a scan finds 1 play members and the AST walk 0, so the walk misses a shape",
    ]);
  });
});
