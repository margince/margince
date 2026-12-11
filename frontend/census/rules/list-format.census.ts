// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Every record list writes a day and an amount one way, through
// src/format/listformat.ts, in its table cells and its board cards alike.
//
// The subjects are the modules that build a list's cells or cards. The banned
// formatters are read from src/format/ too: each exported formatter of a day
// or of money. A time of day is not the contract's.

import ts from "typescript";
import type { CensusFile, CensusRule, CensusTree } from "../tree";

const CONTRACT = "src/format/listformat.ts";

// The names a module that draws list cells or cards reads.
const SUBJECT_NAMES: ReadonlySet<string> = new Set([
  "ListColumn",
  "ListTable",
  "BoardDeal",
  "BoardRecord",
  "BoardMoneyColumn",
]);

// The platform's own day formatters, which no format/ module exports.
const PLATFORM_FORMATTERS = ["toLocaleDateString", "dateTimeFormat"];

const SHIPPED = (file: CensusFile) =>
  file.area === "src" &&
  file.source !== undefined &&
  !/\.(test|stories)\.tsx?$|testkit/.test(file.rel);

/** Every identifier in the module outside an import or an export list. */
function identifiers(source: ts.SourceFile): ts.Identifier[] {
  const found: ts.Identifier[] = [];
  const visit = (node: ts.Node): void => {
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) return;
    if (ts.isIdentifier(node)) found.push(node);
    node.forEachChild(visit);
  };
  visit(source);
  return found;
}

const isSubject = (file: CensusFile) =>
  SHIPPED(file) &&
  file.source !== undefined &&
  identifiers(file.source).some((name) => SUBJECT_NAMES.has(name.text));

const banned = new WeakMap<CensusTree, ReadonlySet<string>>();

/** The exported formatters of a day or an amount in src/format/. */
export function bannedFormatters(tree: CensusTree): ReadonlySet<string> {
  const known = banned.get(tree);
  if (known) return known;
  const names = readFormatters(tree);
  banned.set(tree, names);
  return names;
}

function readFormatters(tree: CensusTree): Set<string> {
  const names = new Set(PLATFORM_FORMATTERS);
  for (const file of tree.files) {
    if (!SHIPPED(file) || !file.rel.startsWith("src/format/")) continue;
    if (file.rel === CONTRACT || file.source === undefined) continue;
    for (const statement of file.source.statements) {
      const name =
        ts.isFunctionDeclaration(statement) &&
        statement.modifiers?.some(
          (modifier) => modifier.kind === ts.SyntaxKind.ExportKeyword,
        )
          ? statement.name?.text
          : undefined;
      if (
        name &&
        /^format\w*(Date|Day|Money)(?!s)/.test(name) &&
        !/Time/.test(name)
      ) {
        names.add(name);
      }
    }
  }
  return names;
}

export const rule: CensusRule = {
  name: "list-format",
  corpus: (tree) => tree.files.filter(isSubject),
  floors: (corpus, tree) => {
    const formatters = bannedFormatters(tree);
    const held = new Set(corpus.map((file) => file.rel));
    // Every list declares one identity column; a module that holds one and
    // is not read means the subject scan went short.
    const missed = tree.files.filter(
      (file) =>
        SHIPPED(file) &&
        /\bfixed: true\b/.test(file.text) &&
        !held.has(file.rel),
    );
    return [
      ...["formatDate", "formatMoney", "formatDayMonthNearYear"]
        .filter((name) => !formatters.has(name))
        .map((name) => `the formatter scan of src/format/ missed ${name}`),
      ...(tree.files.some((file) => file.rel === CONTRACT)
        ? []
        : [`${CONTRACT} is missing`]),
      ...missed.map(
        (file) => `${file.rel} declares a list column the subject scan missed`,
      ),
    ];
  },
  visit: (file, tree) => {
    if (file.source === undefined) return [];
    const formatters = bannedFormatters(tree);
    const source = file.source;
    return identifiers(source)
      .filter((name) => formatters.has(name.text))
      .map((name) => {
        const line =
          source.getLineAndCharacterOfPosition(name.getStart(source)).line + 1;
        return `${file.rel}:${line}: ${name.text}`;
      });
  },
  advice:
    "A list cell or card writes a day with `listDay` (a card: `listDayNear`) " +
    "and an amount with `listMoney`, from src/format/listformat.ts, so every " +
    "list reads alike. A time of day is not the contract's and stays as it is.",
};
