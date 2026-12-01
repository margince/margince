// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { stable } from "../../src/format/collate";
import { playCensus, playFindings, rule } from "./story-play-tags.census";
import { META, onDisk, planted, plantedTree } from "./story-play-tags.testkit";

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

  it("fails a for-of head, Reflect.set with a string key, and a writer named by a const", () => {
    const text = `${META}export const Open = {} as { play?: unknown };
declare const plays: (() => Promise<void>)[];
for (Open.play of plays) {}
for (const item of plays) item;
declare const key: string;
Reflect.set(Open, key, ${fn});
Reflect.set(Open, key, 1);
const method = "defineProperty";
Object[method](Open, "play", { value: ${fn} });
const api = { defineProperty: (target: object, name: string, value: object) => [target, name, value] };
api[method](Open, "play", { value: ${fn} });
`;
    // Any value clears or replaces the slot, so line 8 counts too.
    expect(lines(planted(text))).toEqual(["4", "7", "8", "10"]);
  });

  it("reads a string key to defineProperty as Reflect.set reads it", () => {
    const text = `${META}export const Open = {} as { play?: unknown };
declare const key: string;
Object.defineProperty(Open, key, { value: ${fn} });
Reflect.defineProperty(Open, key, { value: ${fn} });
const table: Record<string, unknown> = {};
Object.defineProperty(table, key, { value: ${fn} });
`;
    expect(lines(planted(text))).toEqual(["4", "5"]);
  });

  it("fails Reflect.set clearing a play under a broad key, and passes a writer a user module declares", () => {
    const text = `${META}export const Open = {} as { play?: unknown };
declare const key: string;
Reflect.set(Open, key, undefined);
declare namespace Local {
  interface ObjectConstructor { defineProperty(target: object, name: string, value: object): void }
}
declare const api: Local.ObjectConstructor;
const method = "defineProperty";
api[method]({}, "play", {});
`;
    expect(lines(planted(text))).toEqual(["4"]);
  });

  it("reads a key typed as a template that may be play", () => {
    const text = `${META}export const Open = {} as { play?: unknown };
declare const near: \`pl\${string}\`;
declare const far: \`arg-\${string}\`;
Open[near] = ${fn};
Open[far] = ${fn};
export const Keyed = { [near]: ${fn} };
`;
    expect(planted(text)).toEqual([
      expect.stringMatching(/#Keyed .*a computed key the checker cannot name/),
      expect.stringMatching(/card\.stories\.tsx:5: a play written after/),
    ]);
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
