// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";
import { descendants } from "./dialoglayout.walk";

// Where a name the loader uses is declared. The caller passes its own lookup,
// bounded by the hops its walk has left, since that walk reads the loader.
type Resolve = (name: ts.Identifier, hops: number) => ts.Node | undefined;

export const called = (x: ts.Expression) =>
  ts.isIdentifier(x)
    ? x.text
    : ts.isPropertyAccessExpression(x)
      ? x.name.text
      : "";

const isImport = (n: ts.Node): n is ts.CallExpression =>
  ts.isCallExpression(n) && n.expression.kind === ts.SyntaxKind.ImportKeyword;

// The export a `{ default: m.X }` among these nodes hands on.
function pickIn(nodes: readonly ts.Node[]): string | undefined {
  const picked = nodes.find(
    (n): n is ts.PropertyAssignment =>
      ts.isPropertyAssignment(n) &&
      n.name.getText() === "default" &&
      ts.isPropertyAccessExpression(n.initializer),
  );
  const member = picked?.initializer;
  return member && ts.isPropertyAccessExpression(member)
    ? member.name.text
    : undefined;
}

// The fulfilment callback of the `.then` chained on an `import()`, where it
// picks the export; none when no `.then` is chained. A rejection handler's
// object is no export. A callback that is no function this walk can read
// answers undefined, since its pick is unknown.
function thenOf(
  load: ts.CallExpression,
  hops: number,
  resolve: Resolve,
): readonly ts.Node[] | undefined {
  let access = load.parent;
  while (ts.isParenthesizedExpression(access)) access = access.parent;
  if (!ts.isPropertyAccessExpression(access) || access.name.text !== "then") {
    return [];
  }
  const call = access.parent;
  if (!ts.isCallExpression(call) || call.expression !== access) return [];
  const [fulfilled] = call.arguments;
  if (!fulfilled) return [];
  const def = ts.isIdentifier(fulfilled) ? resolve(fulfilled, hops) : fulfilled;
  const fn = def && ts.isVariableDeclaration(def) ? def.initializer : def;
  const readable =
    fn &&
    (ts.isArrowFunction(fn) ||
      ts.isFunctionExpression(fn) ||
      ts.isFunctionDeclaration(fn));
  return readable ? [fn, ...descendants(fn)] : undefined;
}

// The one `import()` the helpers a loader calls or is hold, as in
// `lazy(async () => ({ default: (await loadForm()).Form }))`, and the export
// its own `.then` picks. A helper holding two, two helpers holding different
// ones, or a `.then` this walk cannot read, answer none.
function helperLoad(
  lazy: ts.CallExpression,
  inside: readonly ts.Node[],
  hops: number,
  resolve: Resolve,
): { load: ts.CallExpression; pick: string | undefined } | undefined {
  const named = inside.filter(
    (n): n is ts.Identifier =>
      ts.isIdentifier(n) &&
      ((ts.isCallExpression(n.parent) && n.parent.expression === n) ||
        lazy.arguments.includes(n)),
  );
  const held = named.map((n) => {
    const def = resolve(n, hops);
    return def ? descendants(def).filter(isImport) : [];
  });
  if (held.some((found) => found.length > 1)) return undefined;
  const loads = new Set(held.flat());
  const [load] = loads;
  if (!load || loads.size !== 1) return undefined;
  const then = thenOf(load, hops, resolve);
  return then ? { load, pick: pickIn(then) } : undefined;
}

// The module and export a `lazy` loader imports: `default`, or the member its
// `.then((m) => ({ default: m.X }))` hands on. A helper wrapping the loader
// (`lazy(routed(() => import(…)))`) is read through, as is a helper holding it.
// A helper that remaps its module answers only the `default` it remapped.
export function loadedBy(
  x: ts.Expression,
  hops: number,
  resolve: Resolve,
): { from: string; spec: string; name: string } | undefined {
  if (!ts.isCallExpression(x) || called(x.expression) !== "lazy") {
    return undefined;
  }
  const inside = x.arguments.flatMap((a) => [a, ...descendants(a)]);
  const own = inside.find(isImport);
  const held = own ? undefined : helperLoad(x, inside, hops, resolve);
  const load = own ?? held?.load;
  const [spec] = load?.arguments ?? [];
  if (!load || !spec || !ts.isStringLiteralLike(spec)) return undefined;
  const then = own ? thenOf(own, hops, resolve) : [];
  if (!then) return undefined;
  const outer = pickIn(then) ?? pickIn(inside) ?? "default";
  const remapped = held?.pick;
  if (remapped && outer !== "default") return undefined;
  const name = remapped ?? outer;
  return { from: load.getSourceFile().fileName, spec: spec.text, name };
}
