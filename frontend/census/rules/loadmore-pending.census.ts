// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A button that reads the next page of a list refuses a second press with
// `pending`, never `disabled`. Native `disabled` drops focus to <body> in the
// middle of the press and draws no turning mark; Button's `pending` keeps
// focus, refuses the press and shows the wait.
//
// The rule follows a next-page flag (`isFetchingNextPage`) from the read that
// exposes it: through a local `const`, and through each JSX prop that carries
// it bare into a component this tree declares, to every `disabled` that reads
// it. A flag packed into an object prop is read where it is unpacked, as
// LoadMoreButton's `query.isFetchingNextPage` is. A flag renamed by a hook
// before it reaches JSX is not followed.

import ts from "typescript";
import { resolveRelative } from "../../scripts/lib/source-tree";
import type { CensusFile, CensusRule, CensusTree } from "../tree";

/** The flags a paged read sets while it reads one more page. */
export const NEXT_PAGE_FLAGS: ReadonlySet<string> = new Set([
  "isFetchingNextPage",
  "isFetchingPreviousPage",
]);

type Fn = ts.FunctionDeclaration | ts.ArrowFunction | ts.FunctionExpression;

type Component = Readonly<{ file: CensusFile; fn: Fn }>;

/** A component and the prop that hands it a next-page flag. */
type Carry = Readonly<{ from: CensusFile; tag: string; prop: string }>;

type Verdict = Readonly<{
  findings: string[];
  /** JSX attributes in the corpus that are handed a next-page flag. */
  fed: number;
  /** Carrying props followed into the component that declares them. */
  followed: number;
}>;

const bare = (expr: ts.Expression): ts.Expression =>
  ts.isParenthesizedExpression(expr) || ts.isNonNullExpression(expr)
    ? bare(expr.expression)
    : expr;

// `props.loadingMore` names the same carried value as a destructured
// `loadingMore`, so both spell into one key.
function nameOf(expr: ts.Expression): string | undefined {
  if (ts.isIdentifier(expr)) return expr.text;
  if (ts.isPropertyAccessExpression(expr)) {
    if (NEXT_PAGE_FLAGS.has(expr.name.text)) return expr.name.text;
    const owner = bare(expr.expression);
    if (ts.isIdentifier(owner)) return `${owner.text}.${expr.name.text}`;
  }
  return undefined;
}

const isFlag = (name: string | undefined, carried: ReadonlySet<string>) =>
  name !== undefined && (NEXT_PAGE_FLAGS.has(name) || carried.has(name));

/** The expression is the flag itself, or the flag with a fallback. */
export function holdsFlag(
  expr: ts.Expression,
  carried: ReadonlySet<string>,
): boolean {
  const inner = bare(expr);
  if (
    ts.isBinaryExpression(inner) &&
    (inner.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken ||
      inner.operatorToken.kind === ts.SyntaxKind.BarBarToken)
  ) {
    return holdsFlag(inner.left, carried);
  }
  return isFlag(nameOf(inner), carried);
}

/**
 * Anywhere inside the expression, the flag is read. A member name is not a
 * read of the local it spells: `other.loadingMore` is not `loadingMore`.
 */
export function readsFlag(
  node: ts.Node,
  carried: ReadonlySet<string>,
): boolean {
  if (ts.isIdentifier(node)) return isFlag(node.text, carried);
  if (ts.isPropertyAccessExpression(node)) {
    return isFlag(nameOf(node), carried) || readsFlag(node.expression, carried);
  }
  if (ts.isPropertyAssignment(node)) {
    return readsFlag(node.initializer, carried);
  }
  return (
    ts.forEachChild(node, (child) => readsFlag(child, carried) || undefined) ??
    false
  );
}

const attributeValue = (attribute: ts.JsxAttribute) =>
  attribute.initializer !== undefined &&
  ts.isJsxExpression(attribute.initializer)
    ? attribute.initializer.expression
    : undefined;

/**
 * Walks one body with the names that carry the flag in it, and returns the
 * `disabled` attributes that read it and the props that hand it on.
 */
function walkBody(
  file: CensusFile,
  body: ts.Node,
  carried: Set<string>,
): { findings: string[]; carries: Carry[]; fed: number } {
  const findings: string[] = [];
  const carries: Carry[] = [];
  let fed = 0;
  const source = body.getSourceFile();
  const visit = (node: ts.Node): void => {
    if (
      ts.isVariableDeclaration(node) &&
      ts.isIdentifier(node.name) &&
      node.initializer !== undefined &&
      holdsFlag(node.initializer, carried)
    ) {
      carried.add(node.name.text);
    }
    const value = ts.isJsxAttribute(node) ? attributeValue(node) : undefined;
    if (ts.isJsxAttribute(node) && value !== undefined) {
      const prop = node.name.getText(source);
      if (prop === "disabled" && readsFlag(value, carried)) {
        const { line } = source.getLineAndCharacterOfPosition(node.getStart());
        findings.push(
          `${file.rel}:${line + 1}: disabled={${value.getText(source)}} reads a next-page flag`,
        );
      } else if (holdsFlag(value, carried)) {
        fed += 1;
        const tag = node.parent.parent.tagName;
        if (ts.isIdentifier(tag)) {
          carries.push({ from: file, tag: tag.text, prop });
        }
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(body);
  return { findings, carries, fed };
}

// `memo(function …)` and `forwardRef((props, ref) => …)` wrap the function.
function functionIn(expr: ts.Expression): Fn | undefined {
  const inner = bare(expr);
  if (ts.isArrowFunction(inner) || ts.isFunctionExpression(inner)) return inner;
  const first = ts.isCallExpression(inner) ? inner.arguments[0] : undefined;
  return first === undefined ? undefined : functionIn(first);
}

/** The component a file declares at its top level under `name`. */
function declaredIn(source: ts.SourceFile, name: string): Fn | undefined {
  for (const statement of source.statements) {
    if (ts.isFunctionDeclaration(statement) && statement.name?.text === name) {
      return statement;
    }
    if (!ts.isVariableStatement(statement)) continue;
    for (const declaration of statement.declarationList.declarations) {
      if (
        ts.isIdentifier(declaration.name) &&
        declaration.name.text === name &&
        declaration.initializer !== undefined
      ) {
        return functionIn(declaration.initializer);
      }
    }
  }
  return undefined;
}

/** Where an import or a re-export says `name` comes from, and its name there. */
function forwardOf(
  statement: ts.Statement,
  name: string,
): { specifier: string; imported: string } | undefined {
  const named = (elements: readonly ts.ImportOrExportSpecifier[]) =>
    elements.find((element) => element.name.text === name);
  if (
    ts.isImportDeclaration(statement) &&
    ts.isStringLiteral(statement.moduleSpecifier)
  ) {
    const bindings = statement.importClause?.namedBindings;
    const element =
      bindings !== undefined && ts.isNamedImports(bindings)
        ? named(bindings.elements)
        : undefined;
    return element === undefined
      ? undefined
      : {
          specifier: statement.moduleSpecifier.text,
          imported: element.propertyName?.text ?? name,
        };
  }
  if (
    !ts.isExportDeclaration(statement) ||
    statement.moduleSpecifier === undefined ||
    !ts.isStringLiteral(statement.moduleSpecifier)
  ) {
    return undefined;
  }
  const clause = statement.exportClause;
  if (clause === undefined) {
    return { specifier: statement.moduleSpecifier.text, imported: name };
  }
  const element = ts.isNamedExports(clause)
    ? named(clause.elements)
    : undefined;
  return element === undefined
    ? undefined
    : {
        specifier: statement.moduleSpecifier.text,
        imported: element.propertyName?.text ?? name,
      };
}

// A barrel that re-exports a barrel is a hop; this many is past any in the tree.
const MAX_HOPS = 8;

/** The declaration a JSX tag in `file` names, through imports and re-exports. */
function componentOf(
  tree: CensusTree,
  file: CensusFile,
  name: string,
  hops = 0,
): Component | undefined {
  if (file.source === undefined || hops > MAX_HOPS) return undefined;
  const local = declaredIn(file.source, name);
  if (local !== undefined) return { file, fn: local };
  for (const statement of file.source.statements) {
    const forward = forwardOf(statement, name);
    if (forward === undefined) continue;
    const path = resolveRelative(
      file.path,
      forward.specifier,
      (candidate) => tree.at(candidate) !== undefined,
    );
    const next = path === null ? undefined : tree.at(path);
    const found = next && componentOf(tree, next, forward.imported, hops + 1);
    if (found) return found;
  }
  return undefined;
}

/** The name a prop goes by inside the component's body. */
function localOf(fn: Fn, prop: string): string | undefined {
  const param = fn.parameters[0]?.name;
  if (param === undefined) return undefined;
  if (ts.isIdentifier(param)) return `${param.text}.${prop}`;
  if (!ts.isObjectBindingPattern(param)) return undefined;
  for (const element of param.elements) {
    const key = element.propertyName ?? element.name;
    if (
      ts.isIdentifier(key) &&
      key.text === prop &&
      ts.isIdentifier(element.name)
    ) {
      return element.name.text;
    }
  }
  return undefined;
}

/** Every `disabled` the next-page flags reach, in the files and through props. */
export function judge(
  corpus: readonly CensusFile[],
  tree: CensusTree,
): Verdict {
  const findings = new Set<string>();
  const queue: Carry[] = [];
  let fed = 0;
  for (const file of corpus) {
    if (file.source === undefined) continue;
    const pass = walkBody(file, file.source, new Set());
    for (const finding of pass.findings) findings.add(finding);
    queue.push(...pass.carries);
    fed += pass.fed;
  }
  const seen = new Set<string>();
  for (let carry = queue.shift(); carry; carry = queue.shift()) {
    const component = componentOf(tree, carry.from, carry.tag);
    if (component === undefined) continue;
    const local = localOf(component.fn, carry.prop);
    const key = `${component.file.rel}:${component.fn.pos}:${carry.prop}`;
    if (local === undefined || seen.has(key)) continue;
    seen.add(key);
    const pass = walkBody(component.file, component.fn, new Set([local]));
    for (const finding of pass.findings) findings.add(finding);
    queue.push(...pass.carries);
  }
  return { findings: [...findings], fed, followed: seen.size };
}

// The runner hands floors and findings one corpus, so the walk runs once.
const verdicts = new WeakMap<readonly CensusFile[], Verdict>();

function judged(corpus: readonly CensusFile[], tree: CensusTree): Verdict {
  const known = verdicts.get(corpus);
  if (known !== undefined) return known;
  const verdict = judge(corpus, tree);
  verdicts.set(corpus, verdict);
  return verdict;
}

export const rule: CensusRule = {
  name: "loadmore-pending",
  corpus: (tree) =>
    tree.files.filter(
      (file) =>
        (file.area === "src" || file.area === "extensions") &&
        file.rel.endsWith(".tsx"),
    ),
  floors: (corpus, tree) => {
    const { fed, followed } = judged(corpus, tree);
    return [
      ...(fed > 0
        ? []
        : [
            "no JSX attribute is handed a next-page flag: no load-more button was read",
          ]),
      ...(followed > 0
        ? []
        : [
            "no prop carrying a next-page flag was followed into its component",
          ]),
    ];
  },
  across: (corpus, tree) => judged(corpus, tree).findings,
  advice:
    "A button that reads the next page passes its fetching flag to Button's " +
    "`pending` (or uses LoadMoreButton), never to `disabled`: `pending` keeps " +
    "focus on the button, refuses the second press and shows the turning mark.",
};
