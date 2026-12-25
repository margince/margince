// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { parseSource } from "../../scripts/lib/source-tree";
import { plantedFindings, srcDir } from "../tree";
import { rule, secondMarks } from "./verbvolume.census";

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
