// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import type { CensusRule } from "../tree";
import { frontendRoot, srcDir } from "../tree";

export const MIN_CATALOG_ASSERTION_LENGTH = 12;

export function catalogAssertionValues(
  source: ts.SourceFile,
): Map<string, string[]> {
  const values = new Map<string, string[]>();
  const visit = (node: ts.Node) => {
    if (
      ts.isPropertyAssignment(node) &&
      ts.isStringLiteral(node.name) &&
      (ts.isStringLiteral(node.initializer) ||
        ts.isNoSubstitutionTemplateLiteral(node.initializer))
    ) {
      const text = node.initializer.text;
      if (text.length >= MIN_CATALOG_ASSERTION_LENGTH) {
        values.set(text, [...(values.get(text) ?? []), node.name.text]);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return values;
}

function isAssertionText(node: ts.Node): boolean {
  for (let parent = node.parent; parent; parent = parent.parent) {
    if (ts.isCallExpression(parent)) {
      const call = parent.expression;
      const name = ts.isPropertyAccessExpression(call)
        ? call.name.text
        : ts.isIdentifier(call)
          ? call.text
          : "";
      if (
        /^(get|find|query)(All)?By/.test(name) ||
        /^to(HaveTextContent|Contain|Equal|Be|Match)/.test(name)
      ) {
        return true;
      }
    }
    if (
      ts.isStatement(parent) &&
      !ts.isExpressionStatement(parent) &&
      !ts.isVariableStatement(parent)
    ) {
      break;
    }
  }
  return false;
}

const fixtureNames = new Set([
  "name",
  "label",
  "title",
  "description",
  "full_name",
  "display_name",
  "subject",
  "body",
  "children",
]);

function bindsName(pattern: ts.BindingName, name: string): boolean {
  if (ts.isIdentifier(pattern)) return pattern.text === name;
  return pattern.elements.some(
    (element) => ts.isBindingElement(element) && bindsName(element.name, name),
  );
}

function fixtureInitializer(
  identifier: ts.Identifier,
): ts.Expression | undefined {
  for (let scope = identifier.parent; scope; scope = scope.parent) {
    if (!ts.isBlock(scope) && !ts.isSourceFile(scope)) continue;
    for (const statement of scope.statements) {
      if (!ts.isVariableStatement(statement)) continue;
      for (const decl of statement.declarationList.declarations) {
        if (ts.isIdentifier(decl.name) && decl.name.text === identifier.text) {
          return decl.initializer;
        }
        // A destructured binding shadows the outer one, and its value cannot
        // be followed here, so the lookup stops instead of reading the outer.
        if (
          !ts.isIdentifier(decl.name) &&
          bindsName(decl.name, identifier.text)
        )
          return undefined;
      }
    }
  }
  return undefined;
}

function fixtureTextValues(assertion: ts.Node): ReadonlySet<string> {
  const values = new Set<string>();
  const visited = new Set<ts.Node>();
  const inspect = (node: ts.Node) => {
    if (visited.has(node)) return;
    visited.add(node);
    const parent = node.parent;
    if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) {
      if (
        ts.isJsxAttribute(parent) ||
        ts.isJsxExpression(parent) ||
        (ts.isPropertyAssignment(parent) &&
          parent.initializer === node &&
          (ts.isIdentifier(parent.name) || ts.isStringLiteral(parent.name)) &&
          fixtureNames.has(parent.name.text))
      )
        values.add(node.text);
    }
    if (ts.isJsxText(node)) values.add(node.text.trim());
    if (
      ts.isIdentifier(node) &&
      !(
        (ts.isPropertyAssignment(parent) ||
          ts.isPropertyAccessExpression(parent) ||
          ts.isJsxAttribute(parent)) &&
        parent.name === node
      )
    ) {
      const initializer = fixtureInitializer(node);
      if (initializer) {
        // A scalar the render reads by name is fixture text, whatever holds it.
        if (
          ts.isStringLiteral(initializer) ||
          ts.isNoSubstitutionTemplateLiteral(initializer)
        )
          values.add(initializer.text);
        inspect(initializer);
      }
    }
    ts.forEachChild(node, inspect);
  };
  const body = assertionScope(assertion);
  // A hook runs before each test wherever it is declared, so only the test
  // body stops at the assertion.
  const visit = (node: ts.Node, cutoff: number) => {
    if (node !== body && ts.isFunctionLike(node)) {
      const caller = node.parent;
      if (
        !ts.isCallExpression(caller) ||
        !ts.isIdentifier(caller.expression) ||
        !["act", "waitFor", "beforeEach"].includes(caller.expression.text)
      )
        return;
    }
    if (node.pos >= cutoff) return;
    if (
      ts.isCallExpression(node) &&
      ts.isIdentifier(node.expression) &&
      /^(render|mount)([A-Z]|$)/.test(node.expression.text)
    ) {
      for (const argument of node.arguments) inspect(argument);
    }
    ts.forEachChild(node, (child) => visit(child, cutoff));
  };
  visit(body, assertion.pos);
  for (let scope = body.parent; scope; scope = scope.parent) {
    if (!ts.isBlock(scope) && !ts.isSourceFile(scope)) continue;
    for (const statement of scope.statements) {
      if (!ts.isExpressionStatement(statement)) continue;
      const call = statement.expression;
      if (
        ts.isCallExpression(call) &&
        ts.isIdentifier(call.expression) &&
        call.expression.text === "beforeEach"
      )
        visit(call, Number.POSITIVE_INFINITY);
    }
  }
  return values;
}

function assertionScope(node: ts.Node): ts.Node {
  for (let parent = node.parent; parent; parent = parent.parent) {
    if (ts.isFunctionLike(parent) && ts.isCallExpression(parent.parent)) {
      const call = parent.parent;
      const name = call.expression.getText();
      if (/^(it|test)([.(]|$)/.test(name)) return parent;
    }
  }
  return node.getSourceFile();
}

export function assertionFingerprint(node: ts.Node): string {
  const titles: string[] = [];
  for (let parent = node.parent; parent; parent = parent.parent) {
    if (ts.isFunctionLike(parent) && ts.isCallExpression(parent.parent)) {
      const { expression, arguments: args } = parent.parent;
      const name = expression.getText();
      const title = args[0];
      if (
        /^(it|test|describe)([.(]|$)/.test(name) &&
        title &&
        ts.isStringLiteralLike(title)
      ) {
        titles.unshift(title.text);
      }
    }
  }
  return createHash("sha256")
    .update(JSON.stringify([titles, node.getText()]))
    .digest("hex")
    .slice(0, 20);
}

function loadExistingAssertions(): Map<string, number> {
  const contents = readFileSync(
    join(frontendRoot, "census/catalog-assertions-existing.txt"),
    "utf8",
  );
  const counts = new Map<string, number>();
  for (const line of contents.split("\n")) {
    if (!line || line.startsWith("#")) continue;
    const [file, fingerprints] = line.split("\t", 2);
    if (!fingerprints)
      throw new Error(`No catalog assertion fingerprints for ${file}`);
    for (const fingerprint of fingerprints.split(" ")) {
      const key = `${file}:${fingerprint}`;
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
  }
  return counts;
}

type AssertionLiteral =
  | ts.StringLiteral
  | ts.NoSubstitutionTemplateLiteral
  | ts.RegularExpressionLiteral;

function assertionPattern(text: string): RegExp | undefined {
  const end = text.lastIndexOf("/");
  const body = text.slice(1, end);
  const words = body.match(/[\p{L}\p{N} ]+/gu) ?? [];
  if (!words.some((chunk) => chunk.length >= MIN_CATALOG_ASSERTION_LENGTH))
    return undefined;
  try {
    return new RegExp(body, text.slice(end + 1).replace(/[gy]/g, ""));
  } catch {
    return undefined;
  }
}

export function literalCatalogAssertions(
  source: ts.SourceFile,
  values: ReadonlyMap<string, readonly string[]>,
): Array<{ node: AssertionLiteral; keys: readonly string[] }> {
  const found: Array<{ node: AssertionLiteral; keys: readonly string[] }> = [];
  const visit = (node: ts.Node) => {
    if (
      (ts.isStringLiteral(node) ||
        ts.isNoSubstitutionTemplateLiteral(node) ||
        ts.isRegularExpressionLiteral(node)) &&
      !(ts.isPropertyAssignment(node.parent) && node.parent.name === node) &&
      !ts.isTaggedTemplateExpression(node.parent) &&
      isAssertionText(node)
    ) {
      const pattern = ts.isRegularExpressionLiteral(node)
        ? assertionPattern(node.text)
        : undefined;
      const matches = pattern
        ? [...values.keys()].filter((value) => {
            const match = pattern.exec(value);
            return (
              match &&
              value.replace(/^[\p{P}\s]+|[\p{P}\s]+$/gu, "") ===
                match[0].replace(/^[\p{P}\s]+|[\p{P}\s]+$/gu, "")
            );
          })
        : values.has(node.text)
          ? [node.text]
          : [];
      if (matches.length > 0) {
        const fixtures = fixtureTextValues(node);
        const keys = matches
          .filter((value) => !fixtures.has(value))
          .flatMap((value) => values.get(value) ?? []);
        if (keys.length > 0) found.push({ node, keys });
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

export const rule: CensusRule = {
  name: "catalog-assertions",
  corpus: (tree) =>
    tree.files.filter(
      (file) =>
        file.source !== undefined && /\.(test|stories)\.tsx$/.test(file.rel),
    ),
  floors: (corpus, tree) => [
    ...(corpus.length > 500
      ? []
      : ["fewer than 500 test and story modules were read"]),
    ...(tree.at(join(srcDir, "i18n/en.ts"))?.source
      ? []
      : ["the English catalog was not read"]),
  ],
  across: (corpus, tree) => {
    const catalog = tree.at(join(srcDir, "i18n/en.ts"))?.source;
    if (!catalog) {
      return ["the English catalog could not be parsed"];
    }
    const values = catalogAssertionValues(catalog);
    if (values.size < 1000) {
      return [`only ${values.size} long catalog values were read`];
    }
    const existing = loadExistingAssertions();
    const findings = corpus.flatMap((file) => {
      const source = file.source;
      if (!source) {
        return [];
      }
      return literalCatalogAssertions(source, values).flatMap(
        ({ node, keys }) => {
          const fingerprint = `${file.rel}:${assertionFingerprint(node)}`;
          const remaining = existing.get(fingerprint) ?? 0;
          if (remaining > 0) {
            if (remaining === 1) existing.delete(fingerprint);
            else existing.set(fingerprint, remaining - 1);
            return [];
          }
          const line =
            source.getLineAndCharacterOfPosition(node.getStart()).line + 1;
          return [
            `${file.rel}:${line}: catalog text is repeated in an assertion (${fingerprint}); read ${keys.join(" or ")}`,
          ];
        },
      );
    });
    return [
      ...findings,
      ...[...existing.keys()].map(
        (key) => `Remove the catalog assertion baseline entry for ${key}`,
      ),
    ];
  },
  advice:
    "Read rendered English and absence checks through en[key] or translate(). Read fixture data through the fixture when it comes from a helper or API mock.",
};
