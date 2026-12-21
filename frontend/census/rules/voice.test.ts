// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir } from "../tree";
import { ROLES, rule, TOKENS, voiceViolations } from "./voice.census";

describe("Margince speaks in one voice", () => {
  it("refuses a feature that reads the voice tokens itself", () => {
    const refused = (text: string, file = "src/features/x.css") =>
      voiceViolations(file, text).length > 0;
    expect(refused(".say { font: var(--fontVoice); }")).toBe(true);
    expect(refused(".say { font: var(--fontVoiceLead); }")).toBe(true);
    expect(refused(".say { font-family: var(--fontFamilySerif); }")).toBe(true);
    expect(refused('.say { font-family: "Geist Serif", serif; }')).toBe(true);
    expect(refused('.say { font-family: "Newsreader", serif; }')).toBe(true);
    expect(
      refused(
        'export const s = { font: "var(--fontVoice)" };',
        "src/features/x.tsx",
      ),
    ).toBe(true);
  });

  it("allows the two sources, the faces and prose about the voice", () => {
    const allowed = (text: string, file = "src/features/x.css") =>
      voiceViolations(file, text);
    expect(allowed(".t-voice { font: var(--fontVoice); }", ROLES)).toEqual([]);
    expect(
      allowed(
        ':root { --fontVoice: 400 1rem var(--fontFamilySerif); --fontFamilySerif: "Geist Serif"; }',
        TOKENS,
      ),
    ).toEqual([]);
    expect(
      allowed('@font-face { font-family: "Geist Serif"; }', "src/fonts.css"),
    ).toEqual([]);
    expect(allowed("/* once var(--fontVoice) */ .a { }")).toEqual([]);
    expect(
      allowed("// var(--fontVoice) lives in base.css", "src/features/x.ts"),
    ).toEqual([]);
    expect(allowed('<p className="t-voice">x</p>', "src/x.tsx")).toEqual([]);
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
          text: 'const a = "var(--fontVoice)";',
        },
      ]),
    ).toEqual([
      "src/features/planted.css:2 reads --fontVoice — wear t-voice, t-voice-lead or t-voice-greeting instead",
    ]);
  });
});
