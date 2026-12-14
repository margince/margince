import ts from "typescript";
import { parseSource } from "./source-tree.ts";

/** The catalog keys a view carries: those in one of the shared prefix families. */
export function mcpAppKeys(
  catalogKeys: Iterable<string>,
  prefixes: readonly string[],
): ReadonlySet<string> {
  return new Set(
    [...catalogKeys].filter((key) =>
      prefixes.some((prefix) => key.startsWith(prefix)),
    ),
  );
}

/** The object literal a catalog module assigns to its exported constant. */
function catalogObject(source: ts.SourceFile): ts.ObjectLiteralExpression {
  for (const statement of source.statements) {
    if (!ts.isVariableStatement(statement)) continue;
    for (const declaration of statement.declarationList.declarations) {
      let value = declaration.initializer;
      while (
        value &&
        (ts.isAsExpression(value) || ts.isSatisfiesExpression(value))
      ) {
        value = value.expression;
      }
      if (value && ts.isObjectLiteralExpression(value)) return value;
    }
  }
  throw new Error(
    "mcp-apps copy: the catalog module holds no object of messages",
  );
}

function nameOf(property: ts.ObjectLiteralElementLike): string {
  if (
    ts.isPropertyAssignment(property) &&
    (ts.isStringLiteralLike(property.name) || ts.isIdentifier(property.name))
  ) {
    return property.name.text;
  }
  throw new Error("mcp-apps copy: a catalog entry has no literal key");
}

/** The keys a catalog module declares. */
export function catalogKeys(code: string): string[] {
  const source = parseSource("catalog.ts", code);
  return catalogObject(source).properties.map(nameOf);
}

/**
 * cutCatalog returns the catalog module with only the `keep` entries left in
 * its message object. It throws when a kept key is missing, so a language
 * cannot ship a view with a hole in it.
 */
export function cutCatalog(code: string, keep: ReadonlySet<string>): string {
  if (keep.size === 0) throw new Error("mcp-apps copy: no key was kept");
  const source = parseSource("catalog.ts", code);
  const object = catalogObject(source);
  const kept = object.properties.filter((property) =>
    keep.has(nameOf(property)),
  );
  const missing = [...keep].filter(
    (key) => !kept.some((property) => nameOf(property) === key),
  );
  if (missing.length > 0) {
    throw new Error(`mcp-apps copy: the catalog lacks ${missing.join(", ")}`);
  }
  const body = kept
    .map((property) => `${property.getText(source)},`)
    .join("\n");
  return `${code.slice(0, object.getStart(source) + 1)}\n${body}\n${code.slice(object.getEnd() - 1)}`;
}
