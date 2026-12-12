// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Every record list writes a day and an amount through src/format/listformat.ts,
// in its table cells and its board cards alike. A list module may not reach a
// src/format/ export named /^format\w*(Date|Day|Money)(?!s)/ without Time, the
// platform's day formatters, or an Intl date or currency format. The line under
// `// list-format-exact: <reason>` may keep an exact figure, such as a tip.

import ts from "typescript";
import type { CensusFile, CensusRule, CensusTree } from "../tree";

const CONTRACT = "src/format/listformat.ts";

// Hand-named: no module declares which types mark a list's cells or cards.
const SUBJECT_NAMES: ReadonlySet<string> = new Set([
  "ListColumn",
  "ListTable",
  "BoardDeal",
  "BoardRecord",
  "BoardMoneyColumn",
]);

// Subjects the scan must find, whatever else it finds.
const ANCHORS = [
  "src/features/deals/deals.columns.tsx",
  "src/design-system/pipelineboard.tsx",
  "src/features/contacts/contacts.tsx",
  "src/features/companies/companies.list.tsx",
];
const MIN_SUBJECTS = 35;

const PLATFORM_FORMATTERS = ["toLocaleDateString", "dateTimeFormat"];
const INTL_FORMATS: ReadonlySet<string> = new Set([
  "DateTimeFormat",
  "NumberFormat",
]);
const EXACT = /\/\/ list-format-exact: \S/;
const FORMATTER_NAME = /^format\w*(Date|Day|Money)(?!s)/;

const SHIPPED = (file: CensusFile) =>
  file.area === "src" &&
  file.source !== undefined &&
  !/\.(test|stories)\.tsx?$|testkit/.test(file.rel);

function namesASubjectType(source: ts.SourceFile): boolean {
  const visit = (node: ts.Node): boolean => {
    if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) {
      return false;
    }
    if (ts.isIdentifier(node) && SUBJECT_NAMES.has(node.text)) return true;
    return node.forEachChild(visit) ?? false;
  };
  return visit(source);
}

const isSubject = (file: CensusFile) =>
  SHIPPED(file) && file.source !== undefined && namesASubjectType(file.source);

const banned = new WeakMap<CensusTree, ReadonlySet<string>>();

/** The exported formatters of a day or an amount in src/format/. */
export function bannedFormatters(tree: CensusTree): ReadonlySet<string> {
  const known = banned.get(tree);
  if (known) return known;
  const names = readFormatters(tree);
  banned.set(tree, names);
  return names;
}

const exported = (node: ts.HasModifiers) =>
  ts
    .getModifiers(node)
    ?.some((modifier) => modifier.kind === ts.SyntaxKind.ExportKeyword) ??
  false;

function exportedNames(statement: ts.Statement): string[] {
  if (ts.isFunctionDeclaration(statement) && exported(statement)) {
    return statement.name ? [statement.name.text] : [];
  }
  if (ts.isVariableStatement(statement) && exported(statement)) {
    return statement.declarationList.declarations.flatMap((declaration) =>
      ts.isIdentifier(declaration.name) ? [declaration.name.text] : [],
    );
  }
  if (
    ts.isExportDeclaration(statement) &&
    statement.exportClause &&
    ts.isNamedExports(statement.exportClause)
  ) {
    return statement.exportClause.elements.map((element) => element.name.text);
  }
  return [];
}

function readFormatters(tree: CensusTree): Set<string> {
  const names = new Set(PLATFORM_FORMATTERS);
  for (const file of tree.files) {
    if (!SHIPPED(file) || !file.rel.startsWith("src/format/")) continue;
    if (file.rel === CONTRACT || file.source === undefined) continue;
    for (const name of file.source.statements.flatMap(exportedNames)) {
      if (FORMATTER_NAME.test(name) && !/Time/.test(name)) names.add(name);
    }
  }
  return names;
}

const NUMBER_FORMAT = "numberFormat";

// `numbers` holds every local name the module calls numberFormat by.
function isCurrencyNumberFormat(
  call: ts.CallExpression,
  numbers: ReadonlySet<string>,
): boolean {
  const callee = call.expression;
  const named = ts.isPropertyAccessExpression(callee)
    ? callee.name.text === NUMBER_FORMAT
    : ts.isIdentifier(callee) && numbers.has(callee.text);
  return (
    named &&
    call.arguments.some(
      (argument) =>
        ts.isObjectLiteralExpression(argument) &&
        argument.properties.some(
          (property) =>
            ts.isPropertyAssignment(property) &&
            property.name.getText() === "style" &&
            ts.isStringLiteral(property.initializer) &&
            property.initializer.text === "currency",
        ),
    )
  );
}

type Use = Readonly<{ node: ts.Node; name: string }>;

/**
 * Each banned formatter a module reaches, by the name it was exported under.
 * An import alias counts as the formatter it names; a re-export is a use.
 */
function formatterUses(
  source: ts.SourceFile,
  formatters: ReadonlySet<string>,
): Use[] {
  const found: Use[] = [];
  const aliases = new Map<string, string>();
  const numbers = new Set([NUMBER_FORMAT]);
  const visit = (node: ts.Node): void => {
    if (ts.isImportSpecifier(node) || ts.isExportSpecifier(node)) {
      const name = (node.propertyName ?? node.name).text;
      if (ts.isImportSpecifier(node) && name === NUMBER_FORMAT) {
        numbers.add(node.name.text);
      }
      if (!formatters.has(name)) return;
      if (ts.isImportSpecifier(node)) aliases.set(node.name.text, name);
      else found.push({ node, name });
      return;
    }
    if (
      ts.isPropertyAccessExpression(node) &&
      ts.isIdentifier(node.expression) &&
      node.expression.text === "Intl" &&
      INTL_FORMATS.has(node.name.text)
    ) {
      found.push({ node, name: `Intl.${node.name.text}` });
      return;
    }
    if (ts.isCallExpression(node) && isCurrencyNumberFormat(node, numbers)) {
      found.push({ node, name: "numberFormat currency" });
    }
    if (ts.isIdentifier(node)) {
      const name =
        aliases.get(node.text) ??
        (formatters.has(node.text) ? node.text : undefined);
      if (name) found.push({ node, name });
    }
    node.forEachChild(visit);
  };
  visit(source);
  return found;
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
      ...ANCHORS.filter((rel) => !held.has(rel)).map(
        (rel) => `the subject scan missed ${rel}`,
      ),
      ...(corpus.length < MIN_SUBJECTS
        ? [
            `the subject scan found ${corpus.length} modules, under ${MIN_SUBJECTS}`,
          ]
        : []),
    ];
  },
  visit: (file, tree) => {
    if (file.source === undefined) return [];
    const source = file.source;
    const lines = file.text.split("\n");
    return formatterUses(source, bannedFormatters(tree)).flatMap(
      ({ node, name }) => {
        const line =
          source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
        return EXACT.test(lines[line - 2] ?? "")
          ? []
          : [`${file.rel}:${line}: ${name}`];
      },
    );
  },
  advice:
    "A list cell or card writes a day with `listDay` (a card: `listDayNear`) " +
    "and an amount with `listMoney`, from src/format/listformat.ts, so every " +
    "list reads alike. A time of day is not the contract's and stays as it is. " +
    "A figure that must stay exact, such as a tip under a rounded one, goes " +
    "under a `// list-format-exact: <reason>` line.",
};
