// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One AI mark, drawn once. `Button` with variant `ai` or `aiQuiet` renders the
// sparks itself, so a caller that hands it one more draws two. The icon set
// holds no second drawing of the mark: lineicons.census.ts refuses one.

import ts from "typescript";
import { mayHoldLiteral } from "../../scripts/lib/literal-text";
import type { CensusFile, CensusRule } from "../tree";

// Every name a file could draw the AI mark by.
const MARKS: ReadonlySet<string> = new Set([
  "SparksMark",
  "SparksGlyph",
  "Sparkles",
]);

// A computed variant counts as AI, since a lookup can come out as "ai".
// Only a literal naming another variant is known to draw no ✦.
function isAiButton(open: ts.JsxOpeningElement, source: ts.SourceFile) {
  if (open.tagName.getText(source) !== "Button") return false;
  return open.attributes.properties.some(
    (attribute) =>
      ts.isJsxAttribute(attribute) &&
      attribute.name.getText(source) === "variant" &&
      !namesPlainVariant(attribute.initializer),
  );
}

function namesPlainVariant(value: ts.JsxAttributeValue | undefined): boolean {
  const literal = value && ts.isJsxExpression(value) ? value.expression : value;
  return (
    literal !== undefined &&
    ts.isStringLiteral(literal) &&
    !/^ai(Quiet)?$/.test(literal.text)
  );
}

function isAiMark(node: ts.Node, source: ts.SourceFile): boolean {
  const open = ts.isJsxElement(node)
    ? node.openingElement
    : ts.isJsxSelfClosingElement(node)
      ? node
      : undefined;
  return open !== undefined && MARKS.has(open.tagName.getText(source));
}

const lineOf = (node: ts.Node, source: ts.SourceFile) =>
  source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;

/** The line of every AI mark drawn inside an AI button in one module. */
export function secondMarks(source: ts.SourceFile): number[] {
  const lines: number[] = [];
  const walk = (node: ts.Node, inAiButton: boolean) => {
    const inside =
      inAiButton ||
      (ts.isJsxElement(node) && isAiButton(node.openingElement, source));
    if (inside && isAiMark(node, source)) lines.push(lineOf(node, source));
    node.forEachChild((child) => walk(child, inside));
  };
  walk(source, false);
  return lines;
}

const drawsMarkup = (file: CensusFile) =>
  file.source !== undefined &&
  (file.area === "extensions" ||
    (file.area === "src" && file.rel.endsWith(".tsx")));

export const rule: CensusRule = {
  name: "verbvolume",
  corpus: (tree) => tree.files.filter(drawsMarkup),
  floors: (corpus) =>
    corpus.length > 100 ? [] : ["fewer than 100 files were read"],
  visit: (file) =>
    file.source && mayHoldLiteral(file, /Spark/)
      ? secondMarks(file.source).map((line) => `${file.rel}:${line}`)
      : [],
  advice:
    "Button draws the ✦ for variant ai and aiQuiet. Remove the mark the " +
    "caller hands it, or the button draws two. The AI mark is SparksMark, or " +
    "SparksGlyph in an icon's slot (design-system/sparksmark.tsx).",
};
