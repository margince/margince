// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// In a drawer, a refused write or read is WriteRefused; ErrorLine stays for a
// field's fault or a standing state. A drawer's box is modal-drawer.
//
// Misses: a shared child that reads a failure itself (TaskWriteFailure). JSX
// from a capitalised function call. A component handed as a prop. A namespace
// import or `export *`. A hook's string from arguments that read no failure. A
// nested destructure of `error`. A wrapper spreading its props onto Modal. A
// hand-made role="dialog" drawer. A lazy() load through a helper.

import { join, relative, sep } from "node:path";
import ts from "typescript";
import {
  attr,
  boxProps,
  declarations,
  defOf,
  descendants,
  dialogSet,
  elementsIn,
  fnOf,
  handedJsx,
  initOf,
  isDialogTag,
  keyOf,
  modalBoxes,
  opening,
  presetOf,
  primitiveKey,
  propReadBy,
  spreads,
  srcDir,
  upper,
  type Values,
  whereOf,
  within,
} from "../../scripts/lib/dialoglayout";
import { literalTypes } from "../../scripts/lib/dialoglayout.props";
import { definitionOf } from "../../scripts/lib/dialoglayout.tags";
import { handedAt } from "../../scripts/lib/dialogprops";
import { dialogBoxes, type Keys } from "../../scripts/lib/dialogrows";
import { sourceFileAt } from "../../scripts/lib/source-tree";
import { bindingOf } from "../../src/testing/classnames";
import type { CensusFile, CensusRule, CensusTree } from "../tree";

const DRAWER = "modal-drawer";
const MODAL = join(srcDir, "design-system", "modal.tsx");
const PROBLEM = join(srcDir, "lib", "problem.ts");
const DESIGN_SYSTEM = join(srcDir, "design-system") + sep;
// The field count past which modal.tsx turns a form dialog into a drawer.
const SHAPED_BY = "intentForFieldCount";
const MAX_FIELDS = "FORM_DIALOG_MAX_FIELDS";

const FAILURE_MEMBERS = new Set([
  "error",
  "isError",
  "failure",
  "isFetchNextPageError",
]);
const FAILURE_CALLS = new Set(["problemMessageOf", "refusalSentences", "rest"]);
// A query's or mutation's status when its request failed.
const FAILED_STATUS = "error";
// Where a thrown value arrives as a callback's argument.
const THROWN_INTO = new Set(["onError", "catch"]);

const ERROR_PROP = "hands a request's failure to an ErrorLine";
const FAILURE_READ = "draws a request's failure in an ErrorLine";

// Stories are in: a reader copies them. Tests are out: their Modals are fixtures.
const isMarkup = (file: CensusFile) =>
  (file.area === "src" || file.area === "extensions") &&
  /\.(tsx|jsx)$/.test(file.path) &&
  !/\.test\.(tsx|jsx)$/.test(file.path);
const isStory = (path: string) => /\.stories\.(tsx|jsx)$/.test(path);
const inDesignSystem = (n: ts.Node) =>
  n.getSourceFile().fileName.startsWith(DESIGN_SYSTEM);

const unwrapped = (e: ts.Expression): ts.Expression =>
  ts.isAsExpression(e) ||
  ts.isParenthesizedExpression(e) ||
  ts.isNonNullExpression(e) ||
  ts.isSatisfiesExpression(e)
    ? unwrapped(e.expression)
    : e;

const calleeName = (call: ts.CallExpression) => {
  const callee = call.expression;
  return ts.isPropertyAccessExpression(callee)
    ? callee.name.text
    : callee.getText();
};

const propertyOf = (o: ts.ObjectLiteralExpression, name: string) => {
  const member = o.properties.find(
    (p): p is ts.PropertyAssignment =>
      ts.isPropertyAssignment(p) && p.name.getText() === name,
  );
  return member?.initializer;
};

type Shape = Keys & {
  // Each field-count wrapper's key, and the prop it counts.
  counted: ReadonlyMap<string, string>;
  maxFields: number | undefined;
};

// What lib/problem.ts names for a field's fault: its functions and members.
type FieldWords = { fns: ReadonlySet<string>; members: ReadonlySet<string> };

type Scan = {
  shape: Shape;
  field: FieldWords;
  sources: ts.SourceFile[];
  // Every element that renders a component, by the component's definition.
  calls: Map<ts.Node, ts.Node[]>;
  drawers: Set<ts.Node>;
  only: Set<ts.Node>;
  // The calls that decide whether a component is drawer-only.
  uses: Map<ts.Node, ts.Node[]>;
};

function maxFields(): number | undefined {
  const held = declarations(sourceFileAt(MODAL)).get(MAX_FIELDS);
  const init = held && ts.isVariableDeclaration(held) && held.initializer;
  return init && ts.isNumericLiteral(init) ? Number(init.text) : undefined;
}

function fieldWords(): FieldWords {
  const source = sourceFileAt(PROBLEM);
  const named = (n: string) => /Field/.test(n);
  return {
    fns: new Set([...declarations(source).keys()].filter(named)),
    members: new Set(
      descendants(source)
        .filter(ts.isPropertySignature)
        .map((m) => m.name.getText())
        .filter(named),
    ),
  };
}

// The components that pick their dialog's shape from a field count they are
// handed, by the prop that carries it.
function countedWrappers(sources: readonly ts.SourceFile[]) {
  const counted = new Map<string, string>();
  for (const source of sources.filter((s) => s.text.includes(SHAPED_BY))) {
    for (const [, def] of declarations(source)) {
      const call = descendants(def).find(
        (n): n is ts.CallExpression =>
          ts.isCallExpression(n) && n.expression.getText() === SHAPED_BY,
      );
      const [counts] = call?.arguments ?? [];
      const prop = counts && propReadBy(def)(counts);
      if (prop) counted.set(keyOf(def), prop);
    }
  }
  return counted;
}

type Value = string | number | undefined;

// What a const names, here or through an import.
function heldConst(name: ts.Identifier): ts.Expression | undefined {
  const held = definitionOf(name);
  const constant =
    held &&
    ts.isVariableDeclaration(held) &&
    ts.isIdentifier(held.name) &&
    held.parent.flags & ts.NodeFlags.Const;
  return constant && held.initializer ? unwrapped(held.initializer) : undefined;
}

const both = (a: Value[] | undefined, b: Value[] | undefined) =>
  a && b ? [...a, ...b] : undefined;
const numbers = (v: Value[] | undefined) =>
  v?.every((x): x is number => typeof x === "number") ? v : undefined;
const strings = (v: Value[] | undefined) =>
  v?.every((x): x is string | undefined => typeof x !== "number")
    ? v
    : undefined;

const ARITHMETIC = new Map<ts.SyntaxKind, (a: number, b: number) => number>([
  [ts.SyntaxKind.PlusToken, (a, b) => a + b],
  [ts.SyntaxKind.MinusToken, (a, b) => a - b],
  [ts.SyntaxKind.AsteriskToken, (a, b) => a * b],
]);
const EITHER = new Set([
  ts.SyntaxKind.BarBarToken,
  ts.SyntaxKind.QuestionQuestionToken,
]);

// The literals an expression can take: through consts, imports, a prop's
// callers, conditions and arithmetic. Nothing when one of them is not known.
function valuesOf(
  scan: Scan,
  e: ts.Expression | undefined,
  hops = 4,
): Value[] | undefined {
  const x = e && unwrapped(e);
  if (!x || hops < 0) return undefined;
  if (ts.isStringLiteral(x) || ts.isNoSubstitutionTemplateLiteral(x)) {
    return [x.text];
  }
  if (ts.isNumericLiteral(x)) return [Number(x.text)];
  if (x.kind === ts.SyntaxKind.NullKeyword || x.getText() === "undefined") {
    return [undefined];
  }
  if (ts.isConditionalExpression(x)) {
    return both(
      valuesOf(scan, x.whenTrue, hops),
      valuesOf(scan, x.whenFalse, hops),
    );
  }
  if (ts.isBinaryExpression(x)) return binaryValues(scan, x, hops);
  if (ts.isPropertyAccessExpression(x)) return memberValues(scan, x, hops);
  return ts.isIdentifier(x) ? namedValues(scan, x, hops) : undefined;
}

function binaryValues(scan: Scan, x: ts.BinaryExpression, hops: number) {
  const op = x.operatorToken.kind;
  const a = valuesOf(scan, x.left, hops - 1);
  const b = valuesOf(scan, x.right, hops - 1);
  if (EITHER.has(op)) return both(a, b);
  const math = ARITHMETIC.get(op);
  const [l, r] = [numbers(a), numbers(b)];
  return math && l && r
    ? l.flatMap((m) => r.map((n) => math(m, n)))
    : undefined;
}

function memberValues(
  scan: Scan,
  x: ts.PropertyAccessExpression,
  hops: number,
) {
  const held = ts.isIdentifier(x.expression)
    ? heldConst(x.expression)
    : undefined;
  if (held && ts.isArrayLiteralExpression(held) && x.name.text === "length") {
    return [held.elements.length];
  }
  const member =
    held && ts.isObjectLiteralExpression(held)
      ? propertyOf(held, x.name.text)
      : undefined;
  return member && valuesOf(scan, member, hops - 1);
}

function namedValues(scan: Scan, x: ts.Identifier, hops: number) {
  const held = bindingOf(x);
  if (held && ts.isParameter(held)) return calledWith(scan, held, x, hops);
  const init = heldConst(x);
  return init && valuesOf(scan, init, hops - 1);
}

const ownerOf = (param: ts.ParameterDeclaration) => {
  const fn = param.parent;
  return ts.isVariableDeclaration(fn.parent) ? fn.parent : fn;
};

// A prop's values are what its callers hand it, its default where they don't.
function calledWith(
  scan: Scan,
  param: ts.ParameterDeclaration,
  x: ts.Identifier,
  hops: number,
) {
  const def = ownerOf(param);
  const prop = propReadBy(def)(x);
  const calls = scan.calls.get(def) ?? [];
  if (!prop || calls.length === 0) return undefined;
  const each = calls.map((call) =>
    attrValues(scan, call, prop, hops - 1)?.map(
      (v) => v ?? presetOf(def, prop),
    ),
  );
  return each.every((v) => v !== undefined) ? each.flat() : undefined;
}

/** What an element is handed as `name`: by the attribute, else by a spread
 * object, else unset. */
function attrValues(
  scan: Scan,
  el: ts.Node,
  name: string,
  hops = 4,
): Value[] | undefined {
  const own = attr(el, name);
  if (own) return valuesOf(scan, initOf(own), hops);
  const props: readonly ts.JsxAttributeLike[] =
    opening(el)?.attributes.properties ?? [];
  const spread = props.filter(ts.isJsxSpreadAttribute);
  const objects = spread.map((s) => {
    const x = unwrapped(s.expression);
    return ts.isIdentifier(x) ? heldConst(x) : x;
  });
  const literal = objects.filter(
    (o): o is ts.ObjectLiteralExpression =>
      !!o && ts.isObjectLiteralExpression(o),
  );
  if (literal.length < objects.length) return undefined;
  const named = literal.flatMap((o) => propertyOf(o, name) ?? []).at(-1);
  return named ? valuesOf(scan, named, hops - 1) : [undefined];
}

const countedProp = (shape: Shape, n: ts.Node) => {
  const def = defOf(n);
  return def && shape.counted.get(keyOf(def));
};

// A component that renders JSX a caller hands it, in a prop other than
// children, inside its dialog: the caller's element stands for that dialog.
const slots = new WeakMap<ts.Node, { host: ts.Node | undefined }>();
function slotHost(scan: Scan, def: ts.Node): ts.Node | undefined {
  const known = slots.get(def);
  if (known) return known.host;
  const read = propReadBy(def);
  const calls = scan.calls.get(def) ?? [];
  const handsJsx = (prop: string) =>
    calls.some((call) => {
      const a = attr(call, prop);
      return !!a && handedJsx(a).length > 0;
    });
  const slotted = (host: ts.Node) =>
    descendants(host).some((x) => {
      if (
        !ts.isJsxExpression(x) ||
        !x.expression ||
        ts.isJsxAttribute(x.parent)
      )
        return false;
      const prop = read(unwrapped(x.expression));
      return !!prop && prop !== "children" && handsJsx(prop);
    });
  const host = calls.length
    ? elementsIn(fnOf(def)).find(
        (e) => isDialogTag(e, scan.shape.keys) && slotted(e),
      )
    : undefined;
  slots.set(def, { host });
  return host;
}

function slotted(scan: Scan, n: ts.Node) {
  const def = upper(n) ? defOf(n) : undefined;
  return def && !isDialogTag(n, scan.shape.keys)
    ? slotHost(scan, def)
    : undefined;
}

function literalOf(n: ts.Node, name: string) {
  const a = attr(n, name);
  const e = a && initOf(a);
  return e && ts.isStringLiteral(e) ? e.text : undefined;
}

const isDialog = (scan: Scan, n: ts.Node) =>
  literalOf(n, "role") === "dialog" ||
  isDialogTag(n, scan.shape.keys) ||
  countedProp(scan.shape, n) !== undefined ||
  slotted(scan, n) !== undefined;

function boxesAt(scan: Scan, n: ts.Node): string[][] | undefined {
  const def = defOf(n);
  if (def && keyOf(def) === scan.shape.modal) {
    const given = new Map(
      boxProps().map((p): [string, Values] => [
        p,
        strings(attrValues(scan, n, p)) ?? "any",
      ]),
    );
    return modalBoxes(given);
  }
  if (isDialogTag(n, scan.shape.keys)) return dialogBoxes(scan.shape, n);
  const host = slotted(scan, n);
  return host && def
    ? dialogBoxes(scan.shape, host, handedAt(n, def))
    : undefined;
}

// A design-system wrapper is judged at its call sites, and as a drawer itself
// only when every box it can draw is one. A story's demo is not a wrapper.
function drawsDrawer(scan: Scan, n: ts.Node): boolean {
  const prop = countedProp(scan.shape, n);
  if (prop !== undefined) {
    const counts = numbers(attrValues(scan, n, prop));
    const max = scan.shape.maxFields;
    return !counts || max === undefined || counts.some((c) => c > max);
  }
  const drawn = (boxesAt(scan, n) ?? []).map((box) => box.includes(DRAWER));
  const wrapper = inDesignSystem(n) && !isStory(n.getSourceFile().fileName);
  return (
    drawn.length > 0 && (wrapper ? drawn.every(Boolean) : drawn.some(Boolean))
  );
}

// A local name for JSX, or a lower-case function that builds it, renders
// where the name is read.
const isLocal = (
  n: ts.Node,
): n is ts.VariableDeclaration | ts.FunctionDeclaration =>
  (ts.isVariableDeclaration(n) || ts.isFunctionDeclaration(n)) &&
  !!n.name &&
  ts.isIdentifier(n.name) &&
  /^[a-z]/.test(n.name.text);

const reads = new WeakMap<ts.Node, ts.Identifier[]>();
function readsOf(held: ts.VariableDeclaration | ts.FunctionDeclaration) {
  const known = reads.get(held);
  if (known) return known;
  const name = held.name?.getText();
  const found = descendants(held.getSourceFile()).filter(
    (n): n is ts.Identifier =>
      ts.isIdentifier(n) &&
      n.text === name &&
      n !== held.name &&
      bindingOf(n) === held,
  );
  reads.set(held, found);
  return found;
}

// The drawer, or drawer-only component, whose scope holds `n`. A nested
// dialog ends the climb: it is judged as a drawer on its own, or not at all.
function rootOf(scan: Scan, n: ts.Node, hops = 3): ts.Node | undefined {
  for (let a = n.parent; a && !ts.isSourceFile(a); a = a.parent) {
    if (opening(a) && isDialog(scan, a)) {
      return scan.drawers.has(a) ? a : undefined;
    }
    if (scan.only.has(a)) return a;
    const at = hops > 0 && isLocal(a) ? readsOf(a) : [];
    if (at.length > 0) {
      return at.map((r) => rootOf(scan, r, hops - 1)).find(Boolean);
    }
  }
  return undefined;
}

function callsIn(sources: readonly ts.SourceFile[]) {
  const calls = new Map<ts.Node, ts.Node[]>();
  for (const source of sources) {
    for (const e of elementsIn(source)) {
      const def = upper(e) ? defOf(e) : undefined;
      if (!def) continue;
      const known = calls.get(def) ?? [];
      known.push(e);
      calls.set(def, known);
    }
  }
  return calls;
}

// A story that renders a drawer's child alone does not share it with a page.
function usesOf(scan: Scan) {
  const uses = new Map<ts.Node, ts.Node[]>();
  for (const [def, calls] of scan.calls) {
    if (inDesignSystem(def)) continue;
    const at = calls.filter(
      (e) =>
        !isStory(e.getSourceFile().fileName) &&
        !isDialog(scan, e) &&
        !within(e, def),
    );
    if (at.length > 0) uses.set(def, at);
  }
  return uses;
}

function drawerOnly(scan: Scan) {
  for (let grew = true; grew; ) {
    grew = false;
    for (const [def, at] of scan.uses) {
      if (scan.only.has(def)) continue;
      if (at.every((e) => rootOf(scan, e))) {
        scan.only.add(def);
        grew = true;
      }
    }
  }
}

const scans = new WeakMap<CensusTree, Scan>();

function scanned(corpus: readonly CensusFile[], tree: CensusTree): Scan {
  const known = scans.get(tree);
  if (known) return known;
  const sources = corpus.flatMap((file) => file.source ?? []);
  const scan: Scan = {
    shape: {
      ...dialogSet(sources),
      counted: countedWrappers(sources),
      maxFields: maxFields(),
    },
    field: fieldWords(),
    sources,
    calls: callsIn(sources),
    drawers: new Set(),
    only: new Set(),
    uses: new Map(),
  };
  for (const source of sources) {
    for (const e of elementsIn(source)) {
      if (isDialog(scan, e) && drawsDrawer(scan, e)) scan.drawers.add(e);
    }
  }
  scan.uses = usesOf(scan);
  drawerOnly(scan);
  scans.set(tree, scan);
  return scan;
}

// The name a member or attribute is spelled with, not a value read.
const spelled = (n: ts.Identifier) => {
  const p = n.parent;
  return (
    (ts.isPropertyAccessExpression(p) ||
      ts.isPropertyAssignment(p) ||
      ts.isJsxAttribute(p) ||
      ts.isBindingElement(p)) &&
    p.name === n
  );
};

// `const { error } = useMutation()` reads the member as `.error` does.
function unpackedFailure(held: ts.VariableDeclaration, name: string) {
  if (!ts.isObjectBindingPattern(held.name)) return false;
  const b = held.name.elements.find((x) => x.name.getText() === name);
  return !!b && FAILURE_MEMBERS.has((b.propertyName ?? b.name).getText());
}

const thrownInto = (param: ts.ParameterDeclaration) => {
  const at = param.parent.parent;
  if (ts.isPropertyAssignment(at)) return THROWN_INTO.has(at.name.getText());
  if (ts.isJsxExpression(at) && ts.isJsxAttribute(at.parent)) {
    return THROWN_INTO.has(at.parent.name.getText());
  }
  return ts.isCallExpression(at) && THROWN_INTO.has(calleeName(at));
};

// A useState value fails when its setter is ever handed a failure.
const setters = new WeakMap<ts.Node, ts.Expression[]>();
function setterArguments(held: ts.VariableDeclaration, name: string) {
  const pair = ts.isArrayBindingPattern(held.name) ? held.name.elements : [];
  const [value, setter] = pair.map((b) =>
    ts.isBindingElement(b) ? b.name.getText() : "",
  );
  const init = held.initializer && unwrapped(held.initializer);
  const state =
    !!init && ts.isCallExpression(init) && calleeName(init) === "useState";
  if (!state || value !== name || !setter) return [];
  const known = setters.get(held);
  if (known) return known;
  const found = descendants(held.getSourceFile()).flatMap((n) =>
    ts.isCallExpression(n) &&
    ts.isIdentifier(n.expression) &&
    n.expression.text === setter &&
    bindingOf(n.expression) === held
      ? [...n.arguments]
      : [],
  );
  setters.set(held, found);
  return found;
}

function failureAt(scan: Scan, n: ts.Node, hops: number): boolean {
  if (ts.isPropertyAccessExpression(n)) return FAILURE_MEMBERS.has(n.name.text);
  if (
    ts.isElementAccessExpression(n) &&
    ts.isStringLiteralLike(n.argumentExpression)
  ) {
    return FAILURE_MEMBERS.has(n.argumentExpression.text);
  }
  if (ts.isCallExpression(n)) return FAILURE_CALLS.has(calleeName(n));
  if (!ts.isIdentifier(n) || spelled(n)) return false;
  const held = bindingOf(n);
  if (held && ts.isParameter(held)) {
    return thrownInto(held) || handedFailure(scan, held, n, hops);
  }
  if (!held || !ts.isVariableDeclaration(held)) return false;
  if (ts.isCatchClause(held.parent) || unpackedFailure(held, n.text)) {
    return true;
  }
  if (hops <= 0 || within(n, held)) return false;
  const member = returnedMember(held, n.text);
  if (member && fieldOnly(scan, member, hops - 1)) return false;
  const from = [
    ...(held.initializer ? [held.initializer] : []),
    ...setterArguments(held, n.text),
  ];
  return from.some((x) => readsFailure(scan, x, hops - 1));
}

// What `const { m } = f(…)` unpacks, read off the object `f` returns.
function returnedMember(held: ts.VariableDeclaration, name: string) {
  const b = ts.isObjectBindingPattern(held.name)
    ? held.name.elements.find((x) => x.name.getText() === name)
    : undefined;
  const call = held.initializer && unwrapped(held.initializer);
  if (!b || !call || !ts.isCallExpression(call)) return undefined;
  const callee = ts.isIdentifier(call.expression)
    ? definitionOf(call.expression)
    : undefined;
  const fn = callee && fnOf(callee);
  const key = (b.propertyName ?? b.name).getText();
  const returned = fn && ts.isFunctionLike(fn) ? returnedBy(fn) : [];
  const members = returned.flatMap((o) =>
    ts.isObjectLiteralExpression(o)
      ? o.properties.filter((p) => p.name?.getText() === key)
      : [],
  );
  const [member] = members;
  if (members.length !== 1 || !member) return undefined;
  if (ts.isShorthandPropertyAssignment(member)) return member.name;
  return ts.isPropertyAssignment(member) ? member.initializer : undefined;
}

// The expressions a function returns, its own `return`s and not its callbacks'.
function returnedBy(fn: ts.SignatureDeclaration): ts.Expression[] {
  const body = "body" in fn ? fn.body : undefined;
  if (body && !ts.isBlock(body)) return [unwrapped(body)];
  return descendants(fn).flatMap((n) =>
    ts.isReturnStatement(n) &&
    n.expression &&
    ts.findAncestor(n.parent, ts.isFunctionLike) === fn
      ? [unwrapped(n.expression)]
      : [],
  );
}

const fieldOnly = (scan: Scan, x: ts.Node, hops: number) =>
  readsField(scan, x) && !readsFailure(scan, x, hops);

// A prop read here fails when a caller hands it a request's failure.
function handedFailure(
  scan: Scan,
  param: ts.ParameterDeclaration,
  n: ts.Identifier,
  hops: number,
): boolean {
  const def = ownerOf(param);
  const prop = hops > 0 ? propReadBy(def)(n) : undefined;
  if (!prop || prop === "children") return false;
  return (scan.calls.get(def) ?? []).some((call) => {
    const a = attr(call, prop);
    const handed = a && initOf(a);
    return !!handed && readsFailure(scan, handed, hops - 1);
  });
}

// A function whose every parameter read sits in one of lib/problem.ts's field
// readers hands back a field's fault, as `useFieldProblem(save.error)` does.
const fieldFns = new WeakMap<ts.Node, boolean>();
function fieldFunction(scan: Scan, callee: ts.Identifier): boolean {
  const def = definitionOf(callee);
  const fn = def && fnOf(def);
  if (!fn || !ts.isFunctionLike(fn)) return false;
  const known = fieldFns.get(fn);
  if (known !== undefined) return known;
  const body = descendants(fn);
  const params = body.filter(
    (n): n is ts.Identifier =>
      ts.isIdentifier(n) &&
      !spelled(n) &&
      fn.parameters.some((p) => bindingOf(n) === p && n.parent !== p),
  );
  const readers = body.filter((n) => namedFieldReader(scan, n));
  const answer =
    params.length > 0 && params.every((p) => readers.some((r) => within(p, r)));
  fieldFns.set(fn, answer);
  return answer;
}

const namedFieldReader = (scan: Scan, n: ts.Node) =>
  ts.isPropertyAccessExpression(n)
    ? scan.field.members.has(n.name.text)
    : ts.isCallExpression(n) && scan.field.fns.has(calleeName(n));

const fieldReader = (scan: Scan, n: ts.Node) =>
  namedFieldReader(scan, n) ||
  (ts.isCallExpression(n) &&
    ts.isIdentifier(n.expression) &&
    fieldFunction(scan, n.expression));

// A request's failure, read here, through a local name, state or a prop. A
// failure read inside a field reader is that field's fault, not a refusal.
function readsFailure(scan: Scan, x: ts.Node, hops = 3): boolean {
  const all = [x, ...descendants(x)];
  const fields = all.filter((n) => fieldReader(scan, n));
  return all.some(
    (n) => !fields.some((f) => within(n, f)) && failureAt(scan, n, hops),
  );
}

function readsField(scan: Scan, x: ts.Node, hops = 2): boolean {
  return [x, ...descendants(x)].some((n) => {
    if (fieldReader(scan, n)) return true;
    const held = ts.isIdentifier(n) && !spelled(n) ? bindingOf(n) : undefined;
    const init =
      held && ts.isVariableDeclaration(held) ? held.initializer : undefined;
    return hops > 0 && !!init && readsField(scan, init, hops - 1);
  });
}

type Polarity = "failed" | "fine";
const EQUALS = new Set([
  ts.SyntaxKind.EqualsEqualsEqualsToken,
  ts.SyntaxKind.EqualsEqualsToken,
]);
const NOT_EQUALS = new Set([
  ts.SyntaxKind.ExclamationEqualsEqualsToken,
  ts.SyntaxKind.ExclamationEqualsToken,
]);
const BOTH_SIDES = new Set([
  ts.SyntaxKind.AmpersandAmpersandToken,
  ts.SyntaxKind.BarBarToken,
]);
const flip = (p: Polarity | undefined) =>
  p && (p === "failed" ? "fine" : "failed");
const isFailedStatus = (x: ts.Expression) => {
  const e = unwrapped(x);
  return ts.isStringLiteralLike(e) && e.text === FAILED_STATUS;
};

// "failed": the condition holds only when a request failed. "fine": it fails
// only when a request failed, so `&&` and `||` swap which side decides.
const either = (sides: (Polarity | undefined)[], p: Polarity) =>
  sides.includes(p) ? p : undefined;
const every = (sides: (Polarity | undefined)[], p: Polarity) =>
  sides.every((side) => side === p) ? p : undefined;

// Whether a condition holds when a request failed, or when it did not.
function polarity(scan: Scan, e: ts.Expression): Polarity | undefined {
  const x = unwrapped(e);
  if (
    ts.isPrefixUnaryExpression(x) &&
    x.operator === ts.SyntaxKind.ExclamationToken
  ) {
    return flip(polarity(scan, x.operand));
  }
  if (ts.isBinaryExpression(x)) {
    const op = x.operatorToken.kind;
    const status = isFailedStatus(x.left) || isFailedStatus(x.right);
    if (status && EQUALS.has(op)) return "failed";
    if (status && NOT_EQUALS.has(op)) return "fine";
    if (BOTH_SIDES.has(op)) {
      const sides = [polarity(scan, x.left), polarity(scan, x.right)];
      return op === ts.SyntaxKind.AmpersandAmpersandToken
        ? (either(sides, "failed") ?? every(sides, "fine"))
        : (every(sides, "failed") ?? either(sides, "fine"));
    }
  }
  return readsFailure(scan, x) ? "failed" : undefined;
}

const exits = (s: ts.Statement): boolean => {
  if (ts.isReturnStatement(s) || ts.isThrowStatement(s)) return true;
  const last = ts.isBlock(s) ? s.statements.at(-1) : undefined;
  return !!last && exits(last);
};

// The code after `if (c) return` runs only while `c` is false.
function exitedBefore(scan: Scan, block: ts.Block, child: ts.Node) {
  const before: ts.Statement[] = [];
  for (const s of block.statements) {
    if (s === child) break;
    before.push(s);
  }
  return before
    .filter(ts.isIfStatement)
    .some(
      (s) =>
        !s.elseStatement &&
        exits(s.thenStatement) &&
        polarity(scan, s.expression) === "fine",
    );
}

function guardAt(scan: Scan, a: ts.Node, child: ts.Node): boolean {
  if (
    ts.isBinaryExpression(a) &&
    a.operatorToken.kind === ts.SyntaxKind.AmpersandAmpersandToken &&
    a.right === child
  ) {
    return polarity(scan, a.left) === "failed";
  }
  if (ts.isConditionalExpression(a) && a.condition !== child) {
    const want = a.whenTrue === child ? "failed" : "fine";
    return polarity(scan, a.condition) === want;
  }
  if (ts.isIfStatement(a) && a.expression !== child) {
    const want = a.thenStatement === child ? "failed" : "fine";
    return polarity(scan, a.expression) === want;
  }
  if (ts.isCaseClause(a)) return isFailedStatus(a.expression);
  return ts.isBlock(a) && exitedBefore(scan, a, child);
}

// Whether `n` renders only once a request failed, read up to its function.
function failureGuarded(scan: Scan, n: ts.Node, root: ts.Node): boolean {
  let child = n;
  for (let a = n.parent; a && a !== root; child = a, a = a.parent) {
    if (ts.isFunctionLike(a)) return false;
    if (guardAt(scan, a, child)) return true;
  }
  return false;
}

const childrenOf = (n: ts.Node) => (ts.isJsxElement(n) ? n.children : []);

function lineFinding(scan: Scan, n: ts.Node, root: ts.Node) {
  if (attr(n, "error")) return ERROR_PROP;
  const said = childrenOf(n);
  if (said.some((x) => readsFailure(scan, x))) return FAILURE_READ;
  if (attr(n, "standing") || said.some((x) => readsField(scan, x))) {
    return undefined;
  }
  return failureGuarded(scan, n, root) ? FAILURE_READ : undefined;
}

function calloutFinding(scan: Scan, n: ts.Node) {
  const tone = attrValues(scan, n, "tone") ?? [];
  const kind = attrValues(scan, n, "kind") ?? [];
  return tone.includes("danger") && kind.includes("outcome")
    ? "hand-draws a danger outcome Callout"
    : undefined;
}

const isErrorLine = (e: ts.Node, errorLine: string) => {
  const def = upper(e) ? defOf(e) : undefined;
  return def !== undefined && keyOf(def) === errorLine;
};

// The props a component hands an ErrorLine of its own as they come: its
// failure, its words, or every prop spread on.
type Straight = Map<string, "spread" | "named">;
const straights = new WeakMap<ts.Node, Straight>();
function straightProps(def: ts.Node, errorLine: string): Straight {
  const known = straights.get(def);
  if (known) return known;
  const read = propReadBy(def);
  const out: Straight = new Map();
  const lines = elementsIn(fnOf(def)).filter((e) => isErrorLine(e, errorLine));
  for (const line of lines) {
    for (const p of opening(line)?.attributes.properties ?? []) {
      if (ts.isJsxSpreadAttribute(p) && spreads(def, unwrapped(p.expression))) {
        out.set("error", "spread").set("children", "spread");
      }
      const handed =
        ts.isJsxAttribute(p) && p.name.getText() === "error"
          ? initOf(p)
          : undefined;
      const prop = handed && read(unwrapped(handed));
      if (prop && !out.has(prop)) out.set(prop, "named");
    }
    for (const c of childrenOf(line)) {
      const prop =
        ts.isJsxExpression(c) && c.expression && read(unwrapped(c.expression));
      if (prop && !out.has(prop)) out.set(prop, "named");
    }
  }
  straights.set(def, out);
  return out;
}

const handedAs = (call: ts.Node, prop: string): readonly ts.Node[] => {
  if (prop === "children") return childrenOf(call);
  const a = attr(call, prop);
  const e = a && initOf(a);
  return e ? [e] : [];
};

// A wrapper's call site in a drawer hands it what it draws in its ErrorLine.
// A drawer-only wrapper's own `error=` line is judged where it is written.
function wrapperFindings(scan: Scan, errorLine: string): string[] {
  return [...scan.calls].flatMap(([def, calls]) => {
    const straight = straightProps(def, errorLine);
    if (straight.size === 0) return [];
    const own = scan.only.has(def);
    return calls.flatMap((call) => {
      const drawer = scan.drawers.has(call);
      if (!drawer && (inDesignSystem(def) || !rootOf(scan, call))) return [];
      const name = opening(call)?.tagName.getText();
      return [...straight]
        .filter(([p, how]) => !(own && how === "named" && p !== "children"))
        .filter(([p]) => handedAs(call, p).some((x) => readsFailure(scan, x)))
        .map(
          ([p]) =>
            `${whereOf(call)} hands ${p} to ${name}, which draws it in an ErrorLine`,
        );
    });
  });
}

function findings(scan: Scan): string[] {
  const errorLine = primitiveKey("errorline", "ErrorLine");
  const callout = primitiveKey("callout", "Callout");
  const inScope = scan.sources.flatMap((source) =>
    elementsIn(source).flatMap((e) => {
      const def = upper(e) ? defOf(e) : undefined;
      const key = def && keyOf(def);
      if (key !== errorLine && key !== callout) return [];
      const root = rootOf(scan, e);
      if (!root) return [];
      const said =
        key === errorLine
          ? lineFinding(scan, e, root)
          : calloutFinding(scan, e);
      return said ? [`${whereOf(e)} ${said} in a drawer`] : [];
    }),
  );
  return [...new Set([...inScope, ...wrapperFindings(scan, errorLine)])];
}

// Each Modal prop value that draws a drawer whatever the other props are.
function drawerValues(): { prop: string; value: string }[] {
  const fn = declarations(sourceFileAt(MODAL)).get("modalClass");
  const params = fn && ts.isFunctionDeclaration(fn) ? fn.parameters : [];
  return boxProps().flatMap((prop, i) =>
    (literalTypes(params[i]?.type) ?? [])
      .filter((value) => {
        const given = new Map(
          boxProps().map((p) => [p, p === prop ? [value] : ("any" as const)]),
        );
        return modalBoxes(given).every((box) => box.includes(DRAWER));
      })
      .map((value) => ({ prop, value })),
  );
}

// The calls of the component a drawer sits in, when the drawer takes `prop`
// from that component's own prop of the name.
function handingOn(scan: Scan, drawer: ts.Node, prop: string) {
  const a = attr(drawer, prop);
  const e = a && initOf(a);
  const param = e && ts.isIdentifier(e) ? bindingOf(e) : undefined;
  if (!e || !param || !ts.isParameter(param)) return [];
  const def = ownerOf(param);
  return propReadBy(def)(e) === prop ? (scan.calls.get(def) ?? []) : [];
}

// Every JSX attribute that spells a drawer intent as a literal is a drawer the
// walk reached, by where it is written.
function unreached(scan: Scan, corpus: readonly CensusFile[]): string[] {
  const values = drawerValues();
  if (values.length === 0) return [];
  const at = (a: ts.Node) => `${a.getSourceFile().fileName}:${a.getStart()}`;
  const reached = new Set(
    [...scan.drawers].flatMap((d) =>
      values.flatMap(({ prop }) =>
        [d, ...handingOn(scan, d, prop)].flatMap((e) => {
          const a = attr(e, prop);
          return a ? [at(a)] : [];
        }),
      ),
    ),
  );
  const spellsDrawer = (n: ts.Node): n is ts.JsxAttribute => {
    if (!ts.isJsxAttribute(n)) return false;
    const v = initOf(n);
    return (
      v !== undefined &&
      ts.isStringLiteralLike(v) &&
      values.some(
        ({ prop, value }) => n.name.getText() === prop && v.text === value,
      )
    );
  };
  return corpus.flatMap((file) =>
    (file.source ? descendants(file.source) : [])
      .filter(spellsDrawer)
      .filter((a) => !reached.has(at(a)))
      .map((a) => {
        const { line } = a
          .getSourceFile()
          .getLineAndCharacterOfPosition(a.getStart());
        return `${relative(srcDir, file.path)}:${line + 1} spells a drawer intent the walk did not reach`;
      }),
  );
}

function reached(scan: Scan) {
  const confirm = primitiveKey("confirmmodal", "ConfirmModal");
  const by = (test: (key: string | undefined) => boolean) =>
    [...scan.drawers].filter((d) => {
      const def = defOf(d);
      return test(def && keyOf(def));
    }).length;
  return {
    confirm: by((k) => k === confirm),
    counted: by((k) => !!k && scan.shape.counted.has(k)),
    wrapper: by(
      (k) =>
        !!k &&
        k !== confirm &&
        k !== scan.shape.modal &&
        !scan.shape.counted.has(k),
    ),
  };
}

export const rule: CensusRule = {
  name: "drawer-refusal",
  corpus: (tree) => tree.files.filter(isMarkup),
  floors: (corpus, tree) => {
    const scan = scanned(corpus, tree);
    const via = reached(scan);
    const drawers = scan.drawers.size;
    return [
      ...(corpus.length > 400 ? [] : ["400 or fewer modules were read"]),
      ...(drawerValues().length > 0
        ? []
        : [`modalClass in modal.tsx draws no ${DRAWER} box for any intent`]),
      ...(scan.shape.maxFields === undefined
        ? [`modal.tsx no longer sets ${MAX_FIELDS} to a number`]
        : []),
      ...(scan.field.fns.size > 0 && scan.field.members.size > 0
        ? []
        : ["lib/problem.ts names no field reader a field's fault comes from"]),
      ...(drawers >= 60 ? [] : [`the walk found ${drawers} drawers, under 60`]),
      ...unreached(scan, corpus),
      ...(via.confirm > 0 ? [] : ["no drawer was found through ConfirmModal"]),
      ...(via.counted > 0
        ? []
        : [`no drawer was found through a wrapper that calls ${SHAPED_BY}`]),
      ...(via.wrapper > 0
        ? []
        : ["no drawer was found through a {children} wrapper"]),
    ];
  },
  across: (corpus, tree) => findings(scanned(corpus, tree)),
  advice:
    "in a drawer, a refused write or read is WriteRefused: a save's last in DrawerBody, a failed read first in place of the content, a row's in its Panel's PanelNotices. ErrorLine stays for a field's fault or a standing state",
};
