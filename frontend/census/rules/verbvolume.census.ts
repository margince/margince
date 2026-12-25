// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// One AI mark, drawn once. `Button` with variant `ai` or `aiQuiet` renders the
// sparks itself, so a caller that hands it one more draws two. And lucide's
// Sparkles is a second drawing of the same claim, so nothing imports it.

import ts from "typescript";
import { mayHoldLiteral } from "../../scripts/lib/literal-text";
import type { CensusFile, CensusRule } from "../tree";

// Every name a file could draw the AI mark by.
const MARKS: ReadonlySet<string> = new Set([
  "SparksMark",
  "SparksGlyph",
  "Sparkles",
]);

// lucide exports one drawing under several names.
const LUCIDE_SPARKLES = /^(?:Lucide)?(?:Sparkles|Stars)(?:Icon)?$/;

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

/** The line of every name one module takes lucide's Sparkles by: imported,
 *  re-exported, or read off the whole library. */
export function lucideSparkles(source: ts.SourceFile): number[] {
  const lines: number[] = [];
  const libraries = new Set<string>();
  const named = (
    elements: readonly (ts.ImportSpecifier | ts.ExportSpecifier)[],
  ) => {
    for (const element of elements) {
      if (LUCIDE_SPARKLES.test((element.propertyName ?? element.name).text)) {
        lines.push(lineOf(element, source));
      }
    }
  };
  for (const statement of source.statements) {
    const from =
      ts.isImportDeclaration(statement) || ts.isExportDeclaration(statement)
        ? statement.moduleSpecifier
        : undefined;
    if (!from || !ts.isStringLiteral(from) || from.text !== "lucide-react") {
      continue;
    }
    const bound = ts.isImportDeclaration(statement)
      ? statement.importClause?.namedBindings
      : ts.isExportDeclaration(statement)
        ? statement.exportClause
        : undefined;
    if (!bound) continue;
    if (ts.isNamedImports(bound) || ts.isNamedExports(bound)) {
      named(bound.elements);
    } else {
      libraries.add(bound.name.text);
    }
  }
  const walk = (node: ts.Node) => {
    if (
      ts.isPropertyAccessExpression(node) &&
      ts.isIdentifier(node.expression) &&
      libraries.has(node.expression.text) &&
      LUCIDE_SPARKLES.test(node.name.text)
    ) {
      lines.push(lineOf(node, source));
    }
    node.forEachChild(walk);
  };
  if (libraries.size > 0) walk(source);
  return lines;
}

const drawn = (file: CensusFile) =>
  file.source !== undefined &&
  (file.area === "src" || file.area === "extensions");

const drawsMarkup = (file: CensusFile) =>
  file.area === "extensions" || file.rel.endsWith(".tsx");

export const rule: CensusRule = {
  name: "verbvolume",
  corpus: (tree) => tree.files.filter(drawn),
  floors: (corpus) =>
    corpus.filter(drawsMarkup).length > 100
      ? []
      : ["fewer than 100 files were read"],
  visit: (file) => {
    if (!file.source || !mayHoldLiteral(file, /Spark|Stars/)) return [];
    const second = drawsMarkup(file) ? secondMarks(file.source) : [];
    return [
      ...second.map((line) => `${file.rel}:${line}`),
      ...lucideSparkles(file.source).map(
        (line) => `${file.rel}:${line}: lucide's Sparkles`,
      ),
    ];
  },
  advice:
    "Button draws the ✦ for variant ai and aiQuiet. Remove the mark the " +
    "caller hands it, or the button draws two. The AI mark is SparksMark, or " +
    "SparksGlyph in an icon's slot (design-system/sparksmark.tsx), never " +
    "lucide's Sparkles.",
};
