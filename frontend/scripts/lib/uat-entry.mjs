import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { parseSource } from "./source-tree.ts";

function exportsValue(statement) {
  return (
    ts.isExportDeclaration(statement) ||
    ts.isExportAssignment(statement) ||
    statement.modifiers?.some(
      (modifier) => modifier.kind === ts.SyntaxKind.ExportKeyword,
    )
  );
}

function startupImport(statement) {
  if (!ts.isExpressionStatement(statement)) return null;
  const expression = ts.isVoidExpression(statement.expression)
    ? statement.expression.expression
    : statement.expression;
  if (
    !ts.isCallExpression(expression) ||
    expression.expression.kind !== ts.SyntaxKind.ImportKeyword
  )
    return null;
  const [specifier] = expression.arguments;
  return specifier && ts.isStringLiteral(specifier) ? specifier.text : null;
}

// Follow only top-level bootstrap imports. Lazy imports inside components still
// need stories, and a module exporting UI is never a startup-only exclusion.
export function startupModules(entry, read, resolve) {
  const modules = new Set();
  function visit(file) {
    if (!file || modules.has(file)) return;
    const source = parseSource(file, read(file));
    if (source.statements.some(exportsValue)) return;
    modules.add(file);
    for (const statement of source.statements) {
      const specifier = startupImport(statement);
      if (specifier !== null) visit(resolve(file, specifier));
    }
  }
  visit(entry);
  return modules;
}

// The document's own entry module renders the app and exports nothing, so no
// story could cover it. It is read from index.html so a rename still matches;
// with no entry found, nothing is excused and the gate stays strict.
export function entryModule(repoRoot) {
  const html = join(repoRoot, "frontend/index.html");
  if (!existsSync(html)) return null;
  // Each attribute is read on its own, so their order and quotes may vary.
  for (const tag of readFileSync(html, "utf8").matchAll(
    /<script\b([^>]*)>/gi,
  )) {
    const attributes = tag[1];
    // Anchored on whitespace, not \b, so `data-type` never reads as `type`.
    const read = (name) =>
      new RegExp(`(?:^|\\s)${name}\\s*=\\s*("([^"]*)"|'([^']*)')`, "i").exec(
        attributes,
      );
    const type = read("type");
    if (!type || (type[2] ?? type[3]).trim().toLowerCase() !== "module") {
      continue;
    }
    const src = read("src");
    const value = src ? (src[2] ?? src[3]).trim() : "";
    if (value.startsWith("/")) return "frontend" + value;
  }
  return null;
}
