// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { stable } from "../../src/format/collate";
import { type CensusFile, srcDir, treeOf } from "../tree";
import {
  baseList,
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

/** The rule's findings over planted story files, the waiver text applied
 * and the pin set to its length. */
function planted(text: string, waivers = ""): string[] {
  const tree = plantedTree({ "card.stories.tsx": text });
  const pinned = readWaivers(waivers).lines.size;
  return playFindings(playCensus(rule.corpus(tree), tree), waivers, pinned);
}

/** The findings over story files written to a fresh directory, so the
 * checker resolves their imports from disk. */
function onDisk(files: Record<string, string>): string[] {
  const dir = mkdtempSync(join(tmpdir(), "story-play-tags-"));
  try {
    for (const [name, text] of Object.entries(files)) {
      writeFileSync(join(dir, name), text);
    }
    const tree = plantedTree(files, dir);
    return playFindings(playCensus(rule.corpus(tree), tree), "", 0);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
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

  it("reads a tag after blank lines as the first line", () => {
    expect(planted(story("\n\n  // browser: layout"))).toEqual([]);
  });

  // The wrapper's tag speaks for the function it calls, which no story names.
  it("takes a tagged wrapper's reason for the play it wraps", () => {
    const text = `${META}const inner = async () => {};
export const Open = { play: async () => {\n  // browser: keys\n  await inner();\n} };
`;
    expect(planted(text)).toEqual([]);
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
      expect.stringMatching(
        /the play's first line is shaped .* and it is no tag/,
      ),
    ]);
  });

  it("fails a state tag with no reason, no space or no word", () => {
    expect(planted(story("  // state:"))).toEqual([
      expect.stringMatching(/the play's first line says no state/),
    ]);
    expect(planted(story("  // state:    "))).toHaveLength(1);
    expect(planted(story("  // state:the menu is internal"))).toHaveLength(1);
    expect(planted(story("  // state: 42 -"))).toHaveLength(1);
  });

  // A first comment in the shape `// word: text` is read as a tag attempt.
  it("fails a prose comment shaped like a tag, and says why", () => {
    expect(planted(story("  // Note: opens the menu"))).toEqual([
      expect.stringMatching(
        /so it reads as a tag, and it is no tag: .*; or reword the comment$/,
      ),
    ]);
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

  it("fails a waiver line the pin does not cover, and a pin above the list", () => {
    const tree = plantedTree({ "card.stories.tsx": story("") });
    const census = playCensus(rule.corpus(tree), tree);
    expect(playFindings(census, `${KEY}#Open\n`, 0)).toEqual([
      "census/story-play-tags-waivers.txt waives 1 play and the pin is 0; the list only shrinks, so tag the play instead",
    ]);
    expect(playFindings(census, `${KEY}#Open\n`, 2)).toEqual([
      "census/story-play-tags-waivers.txt waives 1 play; lower WAIVED_PLAYS in story-play-tags.census.ts to 1",
    ]);
  });

  it("keeps the waiver of a play it cannot follow, and says only that", () => {
    const text = `${META}function storyOf(play: () => Promise<void>) {\n  return { play };\n}
export const Built = storyOf(async () => {});
`;
    expect(planted(text, `${KEY}#Built\n`)).toEqual([
      expect.stringMatching(/#Built .*its play is a parameter/),
    ]);
  });

  it("fails a waiver line its base lacks, so a swap at the same count fails", () => {
    const text = `${META}export const Old = { play: async () => {} };\nexport const New = { play: async () => {} };\n`;
    const tree = plantedTree({ "card.stories.tsx": text });
    const census = playCensus(rule.corpus(tree), tree);
    const base = {
      kind: "list",
      keys: new Set([`${KEY}#Old`]),
      at: "abc1234567",
    } as const;
    expect(playFindings(census, `${KEY}#New\n`, 1, base)).toEqual([
      `census/story-play-tags-waivers.txt:1 ${KEY}#New is not on the list at abc1234567; the list only shrinks, so tag the play instead`,
      expect.stringMatching(/#Old .*make the play's first/),
    ]);
    expect(
      playFindings(census, `${KEY}#New\n${KEY}#Old\n`, 2, { kind: "absent" }),
    ).toEqual([]);
  });

  describe("the base", () => {
    // git is the boundary here: each stub plays a clone that cannot resolve a base.
    const refuses =
      (said: string) =>
      (args: readonly string[]): string => {
        throw Object.assign(new Error(`git ${args[0]} failed`), {
          stderr: `${said}\nmore`,
        });
      };
    const noOrigin = refuses("fatal: Not a valid object name origin/main");

    it("skips the base comparison outside CI when no base resolves, and fails in CI", () => {
      const local = baseList({}, noOrigin);
      expect(local).toEqual({
        kind: "skipped",
        notice:
          "no base to compare with (fatal: Not a valid object name origin/main); the waiver list's base check is skipped",
      });
      expect(baseList({ CI: "false" }, noOrigin).kind).toBe("skipped");
      expect(baseList({ CI: "0" }, noOrigin).kind).toBe("skipped");
      const ci = baseList({ CI: "true" }, noOrigin);
      expect(ci.kind).toBe("unread");
      const tree = plantedTree({ "card.stories.tsx": story("") });
      const census = playCensus(rule.corpus(tree), tree);
      expect(playFindings(census, `${KEY}#Open\n`, 1, local)).toEqual([]);
      expect(playFindings(census, `${KEY}#Open\n`, 1, ci)).toEqual([
        "census/story-play-tags-waivers.txt: no base to compare with (fatal: Not a valid object name origin/main); set CENSUS_BASE to the commit this change is judged against, so the list cannot be checked against its base",
      ]);
    });

    it("fails a named base that is no commit, everywhere, and never hands git an option", () => {
      expect(
        baseList({ CENSUS_BASE: "0000000000000000000000000000000000000000" }),
      ).toEqual({
        kind: "unread",
        why: "CENSUS_BASE=0000000000000000000000000000000000000000 is not a commit in this clone (fatal: Needed a single revision); fetch it before the census",
      });
      const untouched = (args: readonly string[]): string => {
        throw new Error(`git ran with ${args.join(" ")}`);
      };
      expect(baseList({ CENSUS_BASE: "--output=x" }, untouched)).toEqual({
        kind: "unread",
        why: "CENSUS_BASE=--output=x is not a commit name",
      });
    });

    it("names what failed when git itself does not run", () => {
      const missing = (): string => {
        throw new Error("spawnSync git ENOENT");
      };
      expect(baseList({ CI: "true" }, missing)).toEqual({
        kind: "unread",
        why: "no base to compare with (spawnSync git ENOENT); set CENSUS_BASE to the commit this change is judged against",
      });
    });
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

  // Storybook runs `story.play ?? meta.play`, so a play that comes out
  // undefined runs the meta's.
  it("follows a spread, another story's play and a meta's play", () => {
    const text = `export default { title: "Planted", play: async () => {} };
const Base = { args: {}, play: async () => {\n  // browser: layout\n} };
const Empty = {};
export const Spread = { ...Base };
export const Borrowed = { play: Base.play };
export const Overridden = { ...Base, play: async () => {} };
export const FromMeta = {};
export const NoPlay = { ...Base, play: undefined };
export const BorrowedNone = { play: Empty.play };
`;
    expect(untaggedIn(text)).toEqual([
      `${KEY}#Overridden`,
      `${KEY}#FromMeta`,
      `${KEY}#NoPlay`,
      `${KEY}#BorrowedNone`,
    ]);
  });

  it("follows a meta built by a factory or named by a const", () => {
    const factory = `function metaOf() {\n  return { title: "Planted", play: async () => {} };\n}
const shared = metaOf();
export default shared;
export const FromMeta = {};
`;
    expect(untaggedIn(factory)).toEqual([`${KEY}#FromMeta`]);
  });

  it("follows a const key, and an export under another name", () => {
    const text = `${META}const PLAY = "play";
const Inner = { [PLAY]: async () => {} };
export { Inner as Renamed };
`;
    expect(untaggedIn(text)).toEqual([`${KEY}#Renamed`]);
  });

  it("follows a factory of plays and a factory of stories", () => {
    const text = `${META}const opens = (title: string) => async () => {\n  // state: \${title} opens only on a click\n};
function storyOf() {\n  return { play: async () => {} };\n}
export const Opened = { play: opens("Merge") };
export const Built = storyOf();
`;
    expect(untaggedIn(text)).toEqual([`${KEY}#Built`]);
  });

  it("follows a literal computed key and the meta's excludeStories", () => {
    const text = `export default { title: "Planted", excludeStories: ["helper"] };
export const Inner = { ["play"]: async () => {} };
export const helper = { play: async () => {} };
`;
    expect(untaggedIn(text)).toEqual([`${KEY}#Inner`]);
  });

  describe("across modules", () => {
    it("follows an import to the module that writes the play", () => {
      const [finding] = onDisk({
        "kit.ts": "export async function openView() {}\n",
        "card.stories.tsx": `import { openView } from "./kit";\n${META}export const Open = { play: openView };\n`,
      });
      expect(finding).toMatch(/#Open \(.*kit\.ts:1\)/);
    });

    it("follows a namespace import's member and a call through it", () => {
      const findings = onDisk({
        "kit.ts":
          "export const open = async () => {};\nexport const opens = (title: string) => async () => {};\n",
        "card.stories.tsx": `import * as P from "./kit";\n${META}export const Open = { play: P.open };\nexport const Opens = { play: P.opens("x") };\n`,
      });
      expect(findings).toEqual([
        expect.stringMatching(/#Open \(.*kit\.ts:1\): make the play's first/),
        expect.stringMatching(/#Opens \(.*kit\.ts:2\): make the play's first/),
      ]);
    });

    it("follows a meta imported from another module", () => {
      const findings = onDisk({
        "meta.ts":
          'export const meta = { title: "Planted", play: async () => {} };\n',
        "card.stories.tsx":
          'import { meta } from "./meta";\nexport default meta;\nexport const FromMeta = {};\n',
      });
      expect(findings).toEqual([
        expect.stringMatching(/#FromMeta \(.*meta\.ts:1\)/),
      ]);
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

  it("checks each play a call may return on its own", () => {
    const pick = (first: string, second: string) =>
      `${META}const pick = (a: boolean) => {\n  if (a) return async () => {\n${first}\n  };\n  return async () => {\n${second}\n  };\n};
export const Picked = { play: pick(true) };
`;
    expect(planted(pick("", ""))).toEqual([
      expect.stringMatching(
        /#Picked .*card\.stories\.tsx:3\): make the play's first/,
      ),
      expect.stringMatching(
        /#Picked .*card\.stories\.tsx:6\): make the play's first/,
      ),
    ]);
    expect(
      planted(pick("// browser: keys", "// state: opened by hand")),
    ).toEqual([]);
  });

  it("counts a bare return and a reachable end as no play", () => {
    const head = `${META}const tagged = async () => {\n  // browser: keys\n};\n`;
    expect(
      planted(
        `${head}function pick(flag: boolean) {\n  if (flag) return;\n  return tagged;\n}\nexport const Open = { play: pick(true) };\n`,
      ),
    ).toEqual([
      expect.stringMatching(
        /#Open .*a value that picks between a play and none/,
      ),
    ]);
    expect(
      planted(
        `${head}function pick(flag: boolean) {\n  if (flag) return tagged;\n}\nexport const Open = { play: pick(true) };\n`,
      ),
    ).toEqual([
      expect.stringMatching(
        /#Open .*a value that picks between a play and none/,
      ),
    ]);
    expect(
      planted(
        `${head}function pick(flag: boolean) {\n  if (flag) {\n    return tagged;\n  } else {\n    throw new Error("no");\n  }\n}\nexport const Open = { play: pick(true) };\n`,
      ),
    ).toEqual([]);
  });

  it("follows a switch and a try whose every branch returns", () => {
    const head = `${META}const tagged = async () => {\n  // browser: keys\n};\n`;
    const pick = (body: string) =>
      planted(
        `${head}function pick(flag: string) {\n${body}\n}\nexport const Open = { play: pick("a") };\n`,
      );
    expect(
      pick(
        `  switch (flag) {\n    case "a":\n    case "b":\n      return tagged;\n    default:\n      throw new Error(flag);\n  }`,
      ),
    ).toEqual([]);
    expect(
      pick(`  try {\n    return tagged;\n  } catch {\n    return tagged;\n  }`),
    ).toEqual([]);
    expect(
      pick(
        `  try {\n    if (flag) throw new Error(flag);\n  } finally {\n    return tagged;\n  }`,
      ),
    ).toEqual([]);
    expect(
      pick(`  switch (flag) {\n    case "a":\n      return tagged;\n  }`),
    ).toEqual([
      expect.stringMatching(
        /#Open .*a value that picks between a play and none/,
      ),
    ]);
  });

  it("fails a play reached through a let or var assigned again, and follows a const", () => {
    const head = `${META}const tagged = async () => {\n  // browser: keys\n};\n`;
    expect(
      planted(
        `${head}let run = tagged;\nrun = async () => {};\nexport const Open = { play: run };\n`,
      ),
    ).toEqual([
      expect.stringMatching(/#Open .*a let or var assigned again later/),
    ]);
    expect(
      planted(
        `${head}var run = tagged;\n[run] = [async () => {}];\nexport const Open = { play: run };\n`,
      ),
    ).toEqual([
      expect.stringMatching(/#Open .*a let or var assigned again later/),
    ]);
    expect(
      planted(`${head}let run = tagged;\nexport const Open = { play: run };\n`),
    ).toEqual([]);
    expect(
      planted(
        `${head}const run = tagged;\nexport const Open = { play: run };\n`,
      ),
    ).toEqual([]);
  });

  it("fails a call that may return a play or none", () => {
    const text = `${META}const pick = (a: boolean) => {\n  if (a) return async () => {};\n  return undefined;\n};
export const Picked = { play: pick(true) };
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /#Picked .*a value that picks between a play and none/,
      ),
    ]);
  });

  it("follows each value a factory returns, past a type that drops the play", () => {
    const text = `${META}type S = { args?: object; play?: () => Promise<void> };
function storyOf(a: boolean): Omit<S, "play"> {
  if (a) return { play: async () => {} };
  return { play: async () => {} } as { args?: object };
}
export const Made = storyOf(true);
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /#Made .*card\.stories\.tsx:4\): make the play's first/,
      ),
      expect.stringMatching(
        /#Made .*card\.stories\.tsx:5\): make the play's first/,
      ),
    ]);
  });

  it("fails a spread of a parameter or of a value typed by a type parameter", () => {
    const findings = onDisk({
      "merge.ts":
        "export function merge<P, Q>(a: P, b: Q): P & Q {\n  return { ...a, ...b };\n}\n",
      "card.stories.tsx": `import { merge } from "./merge";\n${META}export const Merged = merge({ args: {} }, { args: {} });\n`,
    });
    expect(findings).toEqual([
      expect.stringMatching(
        /#Merged .*its play is spread in from a parameter, which each caller fills/,
      ),
    ]);
    expect(
      planted(
        `${META}function wrap<T extends object>(value: () => T) {\n  return { ...value() };\n}\nexport const Wrapped = wrap(() => ({}));\n`,
      ),
    ).toEqual([
      expect.stringMatching(
        /#Wrapped .*spread in from a value typed by a type parameter/,
      ),
    ]);
  });

  it("fails a factory that calls itself, directly or through another, as a cycle", () => {
    const direct = `${META}function mk(n: number): object {
  if (n > 0) return mk(n - 1);
  return { play: async () => {} };
}
export const R = mk(2);
`;
    expect(planted(direct)).toEqual([
      expect.stringMatching(/#R .*its play is a story built from a cycle/),
    ]);
    const mutual = `${META}function a(n: number): object {
  if (n > 0) return b(n - 1);
  return { play: async () => {} };
}
function b(n: number): object {
  return a(n);
}
export const R = a(2);
`;
    expect(planted(mutual)).toEqual([
      expect.stringMatching(/#R .*its play is a story built from a cycle/),
    ]);
  });

  it("fails a spread typed any or unknown, a key typed string and a destructured story", () => {
    const text = `${META}declare const anything: any;
declare const something: unknown;
declare const key: string;
declare const source: { A: object };
export const FromAny = { ...anything };
export const FromUnknown = { ...(something as object), ...something };
export const Keyed = { [key]: async () => {} };
export const { A } = source;
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /#FromAny .*its play is spread in from a name with no value written/,
      ),
      expect.stringMatching(/#FromUnknown .*its play is spread in from/),
      expect.stringMatching(/#Keyed .*a computed key the checker cannot name/),
      expect.stringMatching(/#A .*a story bound by destructuring/),
    ]);
  });

  // The type of `c ? A : Z` reduces to Z's when A only adds a play, so each
  // branch is followed on its own.
  it("fails a story, a spread and a meta that pick between plays", () => {
    const head = `declare const c: boolean;
const A = { play: async () => {} };
const Z = {};
`;
    expect(planted(`${head}${META}export const Open = c ? A : Z;\n`)).toEqual([
      expect.stringMatching(
        /#Open .*a story built from a value that picks between a play and none/,
      ),
    ]);
    expect(
      planted(`${head}${META}export const Open = { ...(c ? A : Z) };\n`),
    ).toEqual([
      expect.stringMatching(
        /#Open .*spread in from a value that picks between a play and none/,
      ),
    ]);
    expect(
      planted(`${head}export default c ? A : Z;\nexport const Open = {};\n`),
    ).toEqual([
      expect.stringMatching(
        /#Open .*a meta built from a value that picks between a play and none/,
      ),
    ]);
    expect(planted(`${head}${META}export const Same = c ? A : A;\n`)).toEqual([
      expect.stringMatching(/#Same .*make the play's first/),
    ]);
  });

  it("checks each play of a value that picks between two on its own", () => {
    const pair = (a: string, b: string) => `declare const c: boolean;
const A = { play: async () => {\n${a}\n} };
const B = { play: async () => {\n${b}\n} };
${META}export const Open = c ? A : B;
`;
    expect(planted(pair("// browser: keys", "// browser: drag"))).toEqual([]);
    expect(planted(pair("", "// browser: drag"))).toEqual([
      expect.stringMatching(
        /#Open .*card\.stories\.tsx:2\): make the play's first/,
      ),
    ]);
  });

  it("fails a key typed as a union that holds play", () => {
    const text = `${META}declare const k: "play" | "args";
export const Keyed = { [k]: async () => {} };
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(/#Keyed .*a computed key the checker cannot name/),
    ]);
  });

  it("fails a meta it cannot read whose type holds a play", () => {
    const text = `type Meta = { title: string; play?: () => Promise<void> };
declare const made: Meta;
export default made;
export const FromMeta = {};
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /#FromMeta .*its play is a meta built from a name with no value written/,
      ),
    ]);
  });

  it("fails a story filter that is no literal list", () => {
    const text = `const names = ["A"];
export default { title: "Planted", includeStories: names };
export const A = {};
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /card\.stories\.tsx:2: its includeStories is no list of names and no regex/,
      ),
    ]);
  });

  it("fails a story file the checked program does not hold", () => {
    const tree = plantedTree({ "card.stories.tsx": story("") });
    const stray: CensusFile = {
      path: join(srcDir, "planted", "stray.stories.tsx"),
      rel: "src/planted/stray.stories.tsx",
      area: "src",
      text: "",
      source: undefined,
    };
    const census = playCensus([...rule.corpus(tree), stray], tree);
    expect(playFindings(census, `${KEY}#Open\n`, 1)).toEqual([
      "frontend/src/planted/stray.stories.tsx: the checked program holds no source for this story file",
    ]);
  });

  it("reads through a cast that hides a play", () => {
    const text = `${META}declare const hidden: Record<"play", () => Promise<void>>;
export const Cast = { ...(hidden as {}) };
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(
        /#Cast .*spread in from a name with no value written/,
      ),
    ]);
  });

  // What it still cannot see: a value with no code to read whose declared
  // type holds no play. The type is all the checker has.
  it("sees no play in a value whose type holds none", () => {
    const text = `${META}declare const hidden: { args: object };
export const Typed = { ...hidden };
`;
    const tree = plantedTree({ "card.stories.tsx": text });
    const census = playCensus(rule.corpus(tree), tree);
    expect(census.stories.map(({ play }) => play.kind)).toEqual(["none"]);
  });
});

describe("a play written later", () => {
  const late =
    /a play written after its story; declare a story's play in the story object/;
  const fn = "async () => {}";
  // A line number for each write finding, and any other finding whole.
  const lines = (findings: readonly string[]) =>
    findings.map((finding) =>
      late.test(finding) ? /:(\d+): /.exec(finding)?.[1] : finding,
    );

  it("fails a play no story reaches", () => {
    expect(planted(`${META}const loose = { play: async () => {} };\n`)).toEqual(
      [
        expect.stringMatching(
          /card\.stories\.tsx:2: no story reaches this play/,
        ),
      ],
    );
  });

  it("fails every assignment, whatever its target", () => {
    const text = `${META}export const Late = () => null;
Late.play = ${fn};
Late["play"] = ${fn};
Late.play ??= ${fn};
declare const k: "play" | "args";
Late[k] = 1;
declare const key: string;
(Late as { play?: unknown })[key] = ${fn};
const loose = {} as { play?: unknown };
loose.play ||= ${fn};
`;
    expect(lines(planted(text))).toEqual(["3", "4", "5", "7", "9", "11"]);
  });

  it("fails the library writers, under any alias", () => {
    const text = `${META}export const S = {};
Object.defineProperty(S, "play", { value: ${fn} });
Reflect.defineProperty(S, "play", { value: ${fn} });
Object.defineProperties(S, { play: { value: ${fn} } });
Object.assign(S, { play: ${fn} });
const def = Object.defineProperty;
def(S, "play", { value: ${fn} });
const { assign } = Object;
assign(S, { args: {}, play: ${fn} });
`;
    expect(lines(planted(text))).toEqual(["3", "4", "5", "6", "8", "10"]);
  });

  it("fails Reflect.set, a destructuring target and a computed writer", () => {
    const text = `${META}export const S = {} as { play?: unknown; args?: unknown };
Reflect.set(S, "play", ${fn});
[S.play] = [${fn}];
({ a: S.play } = { a: ${fn} });
[...S["play"]] = [];
Object["defineProperty"](S, "play", { value: ${fn} });
Reflect["set"](S, "play", ${fn});
const m = new Map<string, unknown>();
m.set("play", ${fn});
`;
    expect(lines(planted(text))).toEqual(["3", "4", "5", "6", "7", "8"]);
  });

  it("passes a set destructured from an object that is not the library's", () => {
    const text = `${META}export const S = {};
const api = { set: (target: object, key: string, value: unknown) => [target, key, value] };
const { set } = api;
set(S, "play", ${fn});
const { assign } = Object;
assign(S, { play: ${fn} });
`;
    expect(lines(planted(text))).toEqual(["7"]);
  });

  it("fails the shapes a reachability walk missed", () => {
    const text = `${META}export const A = {};
export const B = {};
const all = { A, B };
for (const s of [A, B] as { play?: unknown }[]) s.play = ${fn};
[A, B].forEach((s: { play?: unknown }) => { s.play = ${fn}; });
Object.values(all).forEach((s: { play?: unknown }) => { s.play = ${fn}; });
function install(...stories: { play?: unknown }[]) { stories[0].play = ${fn}; }
function decorate({ s }: { s: { play?: unknown } }) { s.play = ${fn}; }
const dress = decorate;
dress({ s: A });
install(A);
`;
    expect(lines(planted(text))).toEqual(["5", "6", "7", "8", "9"]);
  });

  it("fails a write in a module a story file imports, a side-effect import too", () => {
    const findings = onDisk({
      "kit.ts": `export function install(s: { play?: unknown }) {\n  s.play = ${fn};\n}\n`,
      "helper.ts": `export const base = {};\nObject.assign(base, { play: ${fn} });\n`,
      "side.ts": `import { base } from "./helper";\n(base as { play?: unknown }).play = ${fn};\n`,
      "card.stories.tsx": `import { install } from "./kit";\nimport "./side";\n${META}export const Open = {};\ninstall(Open);\n`,
    });
    expect(
      findings
        .map((finding) => finding.replace(/^.*\/([\w.]+:\d+):.*$/, "$1"))
        .sort(stable),
    ).toEqual(["helper.ts:2", "kit.ts:2", "side.ts:2"]);
  });

  it("passes a module no story file imports", () => {
    expect(
      onDisk({
        "loose.ts": `export const thing = {} as { play?: unknown };\nthing.play = ${fn};\n`,
        "card.stories.tsx": `${META}export const Open = {};\n`,
      }),
    ).toEqual([]);
  });

  describe("the limits the rule's header states", () => {
    it("does not follow a dynamic import()", () => {
      expect(
        onDisk({
          "late.ts": `export const thing = {} as { play?: unknown };\nthing.play = ${fn};\n`,
          "card.stories.tsx": `${META}export const Open = {};\nvoid import("./late");\n`,
        }),
      ).toEqual([]);
    });

    it("sees no play built through Object.fromEntries", () => {
      const text = `${META}export const Built = Object.fromEntries([["play", ${fn}]]);\n`;
      const tree = plantedTree({ "card.stories.tsx": text });
      const census = playCensus(rule.corpus(tree), tree);
      expect(census.stories.map(({ play }) => play.kind)).toEqual(["none"]);
      expect(playFindings(census, "", 0)).toEqual([]);
    });

    it("exempts a target cast to a DOM type", () => {
      const text = `${META}export const S = {};\n(S as unknown as HTMLMediaElement).play = ${fn};\n`;
      expect(planted(text)).toEqual([]);
    });

    it("counts a plain string key only with a function into a target typed with a play", () => {
      const head = `${META}export const T = {} as { play?: unknown };\ndeclare const key: string;\n`;
      expect(planted(`${head}T[key] = {};\n`)).toEqual([]);
      expect(lines(planted(`${head}T[key] = ${fn};\n`))).toEqual(["4"]);
    });

    it("fails a mocked play on a non-DOM object in an imported module, and passes one typed as the element", () => {
      const story = `import { player } from "./mock";\n${META}export const Open = { args: { player } };\n`;
      const mocked = (declared: string) =>
        onDisk({
          "mock.ts": `${declared}\nplayer.play = async () => {};\n`,
          "card.stories.tsx": story,
        });
      expect(
        mocked("export const player = { paused: true } as { play?: unknown };"),
      ).toEqual([
        expect.stringMatching(/mock\.ts:2: a play written after its story/),
      ]);
      expect(mocked("export const player = {} as HTMLVideoElement;")).toEqual(
        [],
      );
    });
  });

  it("passes a key that cannot be play, a string key with no function, and a map", () => {
    const text = `${META}const Base: Record<string, unknown> = {};
declare const k: "args" | "render";
Base[k] = () => null;
declare const key: string;
Base[key] = {};
Base[key] = () => null;
const routes: Record<string, () => null> = {};
routes[key] = () => null;
export const S = { ...Base };
`;
    expect(planted(text)).toEqual([]);
  });

  // The platform's play is a method of the media element, no story's.
  it("passes a write onto a DOM type that declares play", () => {
    const text = `${META}HTMLMediaElement.prototype.play = async () => {};
declare const video: HTMLVideoElement;
video.play = async () => {};
export const Open = {};
`;
    expect(planted(text)).toEqual([]);
  });
});

describe("the floor", () => {
  const scanOf = (text: string) => {
    const tree = plantedTree({ "card.stories.tsx": text });
    const [file] = rule.corpus(tree);
    return file?.source ? scannedPlays(file.source) : -1;
  };

  it("counts the plays written in code, and none in a comment, string, template, regex or JSX text", () => {
    expect(
      scanOf(
        `// play: no\n/* play: no */\nconst s = { play: a, play() {} };\nconst t = "Press play: now" + 'play: x' + \`play: \${1}\`;\nconst r = /play: x/;\nconst j = <p>Don't press play: now</p>;\n`,
      ),
    ).toBe(2);
  });

  it("counts no ordinary call to a function named play", () => {
    expect(
      scanOf(
        `const play = async (c: unknown) => c;\nawait play(context);\nfoo(1, play);\n`,
      ),
    ).toBe(0);
    expect(scanOf(`const s = { play, async play() {}, play: 1 };\n`)).toBe(2);
    expect(
      scanOf(`foo(a, play(b));\nif (ready) { play(); }\nplay?.(c);\n`),
    ).toBe(0);
    const text = `${META}const play = async (c: unknown) => c;
export const Open = { play: async (c: unknown) => {\n  // browser: keys\n  await play(c);\n} };
`;
    expect(planted(text)).toEqual([]);
  });

  // A type member is no object literal member, so the walk misses it.
  it("names each file whose walk sees fewer plays than its scan, beside the other findings", () => {
    const tree = plantedTree({
      "card.stories.tsx": story(""),
      "short.stories.tsx": `${META}type Shape = { play: () => void };\nexport const T: Shape | undefined = undefined;\n`,
    });
    expect(rule.floors?.(rule.corpus(tree), tree)).toEqual([]);
    expect(playFindings(playCensus(rule.corpus(tree), tree), "", 0)).toEqual([
      "frontend/src/planted/short.stories.tsx: a scan finds 1 play member and the AST walk 0, so the walk misses a shape",
      expect.stringMatching(
        /^frontend\/src\/planted\/card\.stories\.tsx#Open .*make the play's first/,
      ),
    ]);
  });

  it("passes JSX text that says play", () => {
    expect(
      planted(
        `${META}export const Note = { render: () => <p>Press play: now</p> };\n`,
      ),
    ).toEqual([]);
  });
});
