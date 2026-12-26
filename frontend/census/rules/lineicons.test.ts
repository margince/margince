// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { plantedFindings, srcDir } from "../tree";
import {
  CORPUS_FILE,
  foreignNames,
  rule,
  strayIconLines,
} from "./lineicons.census";

const PROBE = join(srcDir, "features", "probe.tsx");

describe("one door to the line icons", () => {
  it.each([
    ["a static import", "probe.tsx", 'import { Mail } from "lucide-react";'],
    [
      "a type import",
      "probe.ts",
      'import type { LucideIcon } from "lucide-react";',
    ],
    ["a re-export", "probe.ts", 'export { Mail } from "lucide-react";'],
    ["a dynamic import", "probe.ts", 'const all = import("lucide-react");'],
    ["a require", "probe.cjs", "const all = require('lucide-react');"],
    ["the vanilla package", "probe.ts", 'import { Mail } from "lucide";'],
    [
      "a package of the same maker",
      "probe.ts",
      'import { x } from "@lucide/lab";',
    ],
    [
      "another icon set",
      "probe.tsx",
      'import { LuMail } from "react-icons/lu";',
    ],
    [
      "a scoped icon set",
      "probe.tsx",
      'import { IconMail } from "@tabler/icons-react";',
    ],
    [
      "an icon made by hand from the factory",
      "probe.tsx",
      'import { lineIcon } from "../design-system/icons/lineicon";',
    ],
    [
      "a path into node_modules",
      "probe.ts",
      'import Mail from "../../node_modules/lucide-react/dist/esm/icons/mail.mjs";',
    ],
    [
      "an mdx page",
      "probe.mdx",
      'import { Mail } from "lucide-react";\n\n<Mail />',
    ],
    [
      "a drawing taken past the index",
      "probe.tsx",
      'import { icon } from "../design-system/icons/glyphs/mail.gen";',
    ],
    [
      "a copied file",
      "probe.tsx",
      'import mail from "../design-system/icons/pixilui/mail.svg?raw";',
    ],
  ])("finds %s", (_shape, file, text) => {
    expect(CORPUS_FILE.test(file), `${file} is outside the corpus`).toBe(true);
    expect(
      strayIconLines(join(srcDir, "features", file), `// probe\n${text}`),
    ).toEqual([2]);
  });

  it("leaves the index alone", () => {
    expect(
      strayIconLines(PROBE, 'import { Mail } from "../design-system/icons";'),
    ).toEqual([]);
  });

  it("lets only the folder itself past, not a file named like it", () => {
    const text = 'import { icon } from "./icons/glyphs/mail.gen";';
    const folder = join(srcDir, "design-system", "icons");
    expect(strayIconLines(join(folder, "index.ts"), text)).toEqual([]);
    expect(strayIconLines(`${folder}.tsx`, text)).toEqual([1]);
  });

  it("reports a planted import through its own corpus", () => {
    const text = 'import { Mail } from "lucide-react";\n';
    expect(plantedFindings(rule, [{ path: PROBE, area: "src", text }])).toEqual(
      ["src/features/probe.tsx:1"],
    );
  });

  it("refuses a second AI mark and a company's logo by name or by file", () => {
    expect(
      foreignNames({
        Mail: "mail",
        Sparkles: "twinkle",
        Assistant: "ai-chat",
        Slack: "brand-slack",
      }),
    ).toEqual([
      "Sparkles: twinkle",
      "Assistant: ai-chat",
      "Slack: brand-slack",
    ]);
  });
});
