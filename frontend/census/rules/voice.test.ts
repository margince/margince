// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";
import { frontendRoot, plantedFindings, srcDir } from "../tree";
import {
  EDITORIAL,
  LADDER_BUBBLE,
  LADDER_SHEET,
  roleClassNames,
  rule,
  TOKENS,
  VOICE_SHEET,
  voiceViolations,
} from "./voice.census";

describe("Margince speaks in one voice", () => {
  it("refuses a feature that reads the voice tokens itself", () => {
    const refused = (text: string, file = "src/features/x.css") =>
      voiceViolations(file, text).length > 0;
    expect(refused(".say { font: var(--fontVoice); }")).toBe(true);
    expect(refused(".say { font: var(--fontVoiceLarge); }")).toBe(true);
    expect(refused(".say { font-family: var(--fontFamilySerif); }")).toBe(true);
    expect(refused('.say { font-family: "Aleo", serif; }')).toBe(true);
    expect(refused(".say { font-family: var(--fontFamilyPaper); }")).toBe(true);
    expect(refused('.say { font-family: "Newsreader", serif; }')).toBe(true);
    expect(
      refused(
        'export const s = { font: "var(--fontVoice)" };',
        "src/features/x.tsx",
      ),
    ).toBe(true);
    expect(refused(".say { font: var(--fontVoice); }", EDITORIAL)).toBe(true);
  });

  it("refuses a sheet that dresses the Voice past its props", () => {
    const refused = (text: string, file = "src/features/x.css") =>
      voiceViolations(file, text);
    expect(refused(".row .voice { margin: 0; }")).toHaveLength(1);
    expect(refused(".row .voice-bubble { padding: 0; }")).toHaveLength(1);
    expect(refused(".row .voice-name { display: none; }")).toHaveLength(1);
    expect(refused("[data-voice] { color: red; }")).toHaveLength(1);
    expect(refused(".voice[data-follows] { gap: 0; }")).toHaveLength(2);
    expect(refused(".row .voice-mark { fill: red; }")).toHaveLength(1);
    expect(refused(".voice[data-quiet] { }")).toHaveLength(2);
    expect(refused("[data-inline][data-voice] { }")).toHaveLength(2);
    expect(refused(":is(.voice, .row)[data-wide] { }")).toHaveLength(2);
    expect(refused(".row > .voice:not([data-follows]) { }")).toHaveLength(2);
    expect(refused("[data-inline] .voice-words { }")).toHaveLength(1);
    expect(refused(".row .voice-block { margin: 0; }")).toHaveLength(1);
    expect(refused(".row > .voice-block-meta { margin: 0; }")).toHaveLength(1);
    expect(
      refused(".voicekind, .ob-voice-speaker, .voice-knowledge { }"),
    ).toEqual([]);
    expect(refused(".row .voice { margin: 0; }", VOICE_SHEET)).toEqual([]);
  });

  it("lets the ladder's sheet name the bubble as a pane, and nothing more", () => {
    const refused = (text: string, file = LADDER_SHEET) =>
      voiceViolations(file, text);
    const listed = `:where(\n  .card,\n  ${LADDER_BUBBLE},\n  .panel\n) { }`;
    expect(refused(listed)).toEqual([]);
    expect(refused(listed, "src/features/x.css")).toHaveLength(2);
    expect(refused(":where(.voice-bubble) { }")).toHaveLength(1);
    expect(refused(`${LADDER_BUBBLE}-wide { }`)).toHaveLength(1);
    expect(refused(`.row ${LADDER_BUBBLE} { }`)).toHaveLength(2);
    expect(refused(`${LADDER_BUBBLE}:hover { }`)).toHaveLength(2);
    expect(refused(".voice { }")).toHaveLength(1);
    expect(refused(".row { font: var(--fontVoice); }")).toHaveLength(1);
    expect(
      readFileSync(join(frontendRoot, LADDER_SHEET), "utf8").includes(
        LADDER_BUBBLE,
      ),
    ).toBe(true);
  });

  it("leaves another component its own attributes of the same names", () => {
    const refused = (text: string) =>
      voiceViolations("src/features/x.css", text);
    for (const attribute of [
      '[data-tone="ai"]',
      "[data-quiet]",
      "[data-inline]",
      "[data-wide]",
      "[data-follows]",
    ]) {
      expect(refused(`.card${attribute} { }`), attribute).toEqual([]);
      expect(refused(`.row > ${attribute} { }`), attribute).toEqual([]);
    }
  });

  it("refuses the retired class names, in code, sheets and comments", () => {
    const named = (text: string) => roleClassNames("src/x.tsx", text);
    expect(named('<p className="t-voice">x</p>')).toHaveLength(1);
    expect(named('<p className="t-voice-lead">x</p>')).toHaveLength(1);
    expect(named(".daily .t-voice-row { }")).toHaveLength(1);
    expect(named("// wears t-voice-greeting")).toHaveLength(1);
    expect(named('{ id: "chat-voice" }')).toEqual([]);
  });

  it("allows the sources, the faces, the editorial serif and prose about the voice", () => {
    const allowed = (text: string, file = "src/features/x.css") =>
      voiceViolations(file, text);
    expect(
      allowed(".voice-bubble { font: var(--fontVoice); }", VOICE_SHEET),
    ).toEqual([]);
    expect(
      allowed(
        ".daily .t-editorial { font-family: var(--fontFamilyPaper); }",
        EDITORIAL,
      ),
    ).toEqual([]);
    expect(
      allowed(
        ':root { --fontVoice: 400 1rem var(--fontFamilySerif); --fontFamilySerif: "Aleo"; }',
        TOKENS,
      ),
    ).toEqual([]);
    expect(
      allowed('@font-face { font-family: "Aleo"; }', "src/fonts.css"),
    ).toEqual([]);
    expect(allowed("/* once var(--fontVoice) and .voice */ .a { }")).toEqual(
      [],
    );
    expect(
      allowed("// var(--fontVoice) lives in voice.css", "src/features/x.ts"),
    ).toEqual([]);
  });

  it("reports a planted copy through its own corpus", () => {
    expect(
      plantedFindings(rule, [
        {
          path: join(srcDir, "features", "planted.css"),
          area: "src",
          text: "\n.row-say { font: var(--fontVoice); }",
        },
        {
          path: join(srcDir, "features", "planted.test.ts"),
          area: "src",
          text: 'const a = "var(--fontVoice)";\nconst b = "t-voice";',
        },
      ]),
    ).toEqual([
      "src/features/planted.css:2 reads --fontVoice: set the words with <Voice> instead",
      "src/features/planted.test.ts:2 names t-voice: the voice is the <Voice> component now",
    ]);
  });

  // The census tree holds no Markdown, so a page under src is read here.
  it("finds no retired class name on a page under src", () => {
    const pages = readdirSync(srcDir, { recursive: true, encoding: "utf8" })
      .filter((path) => path.endsWith(".md"))
      .map((path) => join(srcDir, path));
    expect(pages.length).toBeGreaterThan(0);
    expect(
      pages.flatMap((path) =>
        roleClassNames(
          relative(frontendRoot, path),
          readFileSync(path, "utf8"),
        ),
      ),
    ).toEqual([]);
  });
});
