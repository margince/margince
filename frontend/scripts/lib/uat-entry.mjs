import { existsSync, readFileSync, realpathSync, statSync } from "node:fs";
import { join, relative, resolve, sep } from "node:path";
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
  // A script tag inside an HTML comment loads nothing, so it names no entry.
  const markup = readFileSync(html, "utf8").replace(/<!--[\s\S]*?-->/g, "");
  // Each attribute is read on its own, so their order and quotes may vary.
  for (const tag of markup.matchAll(/<script\b([^>]*)>/gi)) {
    const attributes = tag[1];
    // Anchored on whitespace, not \b, so `data-type` never reads as `type`.
    const read = (name) => {
      const found = new RegExp(
        `(?:^|\\s)${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s"'>]+))`,
        "i",
      ).exec(attributes);
      return found ? (found[1] ?? found[2] ?? found[3]).trim() : null;
    };
    if (read("type")?.toLowerCase() !== "module") continue;
    // A fragment names no part of the file, so the path ends before it.
    const src = (read("src") ?? "").split("#")[0];
    // Only a file under frontend/ counts: a URL with a scheme, a
    // protocol-relative URL, a path with a query, a directory or a path that
    // climbs out names none. A relative src resolves against index.html, which
    // sits in frontend/. The check reads real paths, so a symlink out of
    // frontend/ climbs out too.
    if (src === "" || src.startsWith("//") || /^[a-z][a-z0-9+.-]*:/i.test(src))
      continue;
    const frontend = join(repoRoot, "frontend");
    const file = resolve(frontend, src.startsWith("/") ? `.${src}` : src);
    if (!existsSync(file) || !statSync(file).isFile()) continue;
    if (realpathSync(file).startsWith(realpathSync(frontend) + sep)) {
      return `frontend/${relative(frontend, file)}`;
    }
  }
  return null;
}
