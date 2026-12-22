// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A dialog's Cancel leaves as its X does. In a file that draws a dialog, a
// `Button` named Cancel with a close function as its `onClick` skips the
// dialog's own way out. It never asks before it discards a draft. It also
// ignores a write that is out. `DialogCancel` takes that way out.

import ts from "typescript";
import { parseSource } from "../../scripts/lib/source-tree";
import type { CensusFile, CensusRule } from "../tree";

const HOME = "src/design-system/dialogcancel.tsx";
const DRAWS_A_DIALOG =
  /\b(Modal|RecordFormDialog|ConfirmModal|FieldEditDialog|DrawerBody|DrawerFoot)\b/;
const CLOSE_NAME = /^(onClose|onCancel|close|closeEntry)$/;
const CANCEL_KEY = /cancel/i;
const CORPUS_FLOOR = 100;

// Identifiers the handler names itself, not those inside a function it builds:
// `() => setStep(1)` is a verb of its own, `onClose` is the close passed through.
function passedThrough(node: ts.Node): string[] {
  if (ts.isIdentifier(node)) return [node.text];
  if (ts.isArrowFunction(node) || ts.isFunctionExpression(node)) return [];
  const names: string[] = [];
  node.forEachChild((child) => {
    names.push(...passedThrough(child));
  });
  return names;
}

function namesCancel(node: ts.Node): boolean {
  if (ts.isStringLiteralLike(node)) return CANCEL_KEY.test(node.text);
  let found = false;
  node.forEachChild((child) => {
    found = found || namesCancel(child);
  });
  return found;
}

export function findingsIn(path: string, text: string): string[] {
  if (!DRAWS_A_DIALOG.test(text)) return [];
  const source = parseSource(path, text);
  const findings: string[] = [];
  const visit = (node: ts.Node) => {
    const opening = ts.isJsxElement(node)
      ? node.openingElement
      : ts.isJsxSelfClosingElement(node)
        ? node
        : undefined;
    if (opening?.tagName.getText() === "Button") {
      const onClick = opening.attributes.properties.find(
        (p): p is ts.JsxAttribute =>
          ts.isJsxAttribute(p) && p.name.getText() === "onClick",
      );
      const handler = onClick?.initializer;
      const raw =
        handler !== undefined &&
        passedThrough(handler).some((name) => CLOSE_NAME.test(name));
      if (raw && namesCancel(node)) {
        const { line } = source.getLineAndCharacterOfPosition(node.getStart());
        findings.push(
          `${path}:${line + 1}: a Cancel Button calls its close directly`,
        );
      }
    }
    node.forEachChild(visit);
  };
  visit(source);
  return findings;
}

const isCorpus = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  /\.tsx$/.test(file.path) &&
  !/\.(test|stories)\.tsx$/.test(file.path) &&
  !file.rel.endsWith(HOME);

export const rule: CensusRule = {
  name: "dialogcancel",
  corpus: (tree) => tree.files.filter(isCorpus),
  floors: (corpus, tree) => [
    ...(tree.files.some((file) => file.rel.endsWith(HOME))
      ? []
      : [`${HOME} is exempt but absent`]),
    ...(corpus.length >= CORPUS_FLOOR
      ? []
      : [`fewer than ${CORPUS_FLOOR} modules were read`]),
    ...(corpus.some((file) => DRAWS_A_DIALOG.test(file.text))
      ? []
      : ["no module draws a dialog"]),
  ],
  visit: (file) => findingsIn(file.rel, file.text),
  advice:
    "A dialog's Cancel is <DialogCancel onClose={…}> from design-system/dialogcancel, so it closes the way the X does.",
};
