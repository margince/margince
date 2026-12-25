// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { parseSource } from "../../scripts/lib/source-tree";
import { plantedFindings, srcDir } from "../tree";
import { lucideSparkles, rule, secondMarks } from "./verbvolume.census";

const marks = (markup: string) =>
  secondMarks(parseSource("planted.tsx", `const a = (${markup});`));

describe("an AI verb is handed no second mark", () => {
  it("sees a mark inside an ai, aiQuiet or computed variant", () => {
    for (const mark of ["SparksMark", "SparksGlyph", "Sparkles"]) {
      expect(
        marks(`<Button variant="ai"><${mark} />Draft</Button>`),
        mark,
      ).toEqual([1]);
    }
    expect(
      marks(`<Button variant={"aiQuiet"}><span><SparksMark /></span></Button>`),
    ).toEqual([1]);
    expect(marks(`<Button variant={kind}><SparksMark /></Button>`)).toEqual([
      1,
    ]);
  });

  it("leaves a plain variant and a mark outside a button alone", () => {
    expect(marks(`<Button variant="primary"><SparksMark /></Button>`)).toEqual(
      [],
    );
    expect(
      marks(`<div><SparksMark /><Button variant="ai">x</Button></div>`),
    ).toEqual([]);
  });

  it("reports a planted second mark through its own corpus and visit", () => {
    const text = `const a = (\n<Button variant="ai"><SparksMark /></Button>);\n`;
    expect(
      plantedFindings(rule, [
        { path: join(srcDir, "features", "planted.tsx"), area: "src", text },
        { path: join(srcDir, "features", "planted.ts"), area: "src", text },
      ]),
    ).toEqual(["src/features/planted.tsx:2"]);
  });
});

describe("lucide's Sparkles", () => {
  const taken = (text: string) =>
    lucideSparkles(parseSource("planted.tsx", text));

  it("is refused under every name an import can take it by", () => {
    for (const text of [
      'import { Mail, Sparkles } from "lucide-react";',
      'import { Sparkles as Star } from "lucide-react";',
      'import { SparklesIcon } from "lucide-react";',
      'import { LucideSparkles } from "lucide-react";',
      'export { Sparkles } from "lucide-react";',
      'import * as Icons from "lucide-react"; const a = Icons.Sparkles;',
    ]) {
      expect(taken(text), text).toEqual([1]);
    }
  });

  it("leaves another lucide glyph and the design system's own mark alone", () => {
    expect(taken('import { Mail } from "lucide-react";')).toEqual([]);
    expect(
      taken('import { SparksMark } from "../design-system/sparksmark";'),
    ).toEqual([]);
  });

  it("is found in a module that draws no markup of its own", () => {
    expect(
      plantedFindings(rule, [
        {
          path: join(srcDir, "features", "plant", "icons.ts"),
          area: "src",
          text: 'import { Sparkles } from "lucide-react";\nexport const A = Sparkles;\n',
        },
      ]),
    ).toEqual(["src/features/plant/icons.ts:1: lucide's Sparkles"]);
  });
});

describe("the mark's prefilter", () => {
  it("reads a second mark, whose tag no escape can spell", () => {
    expect(
      plantedFindings(rule, [
        {
          path: join(srcDir, "features", "plant", "a.tsx"),
          area: "src",
          text: 'export const A = () => <Button variant="ai"><SparksMark /></Button>;\n',
        },
      ]),
    ).toHaveLength(1);
  });
});
