// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";
import {
  ANY_OR_UNKNOWN,
  isAssignment,
  keyText,
  mayBePlayKey,
  nameOf,
  unwrap,
} from "./story-play-keys.ts";

// A story's play is declared in the story object, where the census follows
// it. Any later write of a member named play is refused, whatever its target.
// That holds in a story file and in each module one imports, so no path to a
// story needs tracing.

// The functions that write members by name, and where they find the name: a
// key argument, or the members of the objects they copy in.
type WriterKind = "key" | "set" | "members" | undefined;
const WRITERS = new Map<string, NonNullable<WriterKind>>([
  ["defineProperty", "key"],
  ["assign", "members"],
  ["defineProperties", "members"],
  ["set", "set"],
]);
const OWNERS = new Set(["ObjectConstructor", "Reflect", "Object"]);

/** The places a destructuring assignment writes to. */
function targetsOf(
  pattern: ts.ArrayLiteralExpression | ts.ObjectLiteralExpression,
): ts.Expression[] {
  if (ts.isArrayLiteralExpression(pattern)) {
    return pattern.elements.map((item) =>
      ts.isSpreadElement(item) ? item.expression : item,
    );
  }
  return pattern.properties.flatMap((member) => {
    if (ts.isPropertyAssignment(member)) return [member.initializer];
    return ts.isSpreadAssignment(member) ? [member.expression] : [];
  });
}

/** The interface or namespace a library declaration sits in. */
function holderOf(declared: ts.Node): string | undefined {
  const holder = declared.parent;
  if (ts.isInterfaceDeclaration(holder)) return holder.name.text;
  return ts.isModuleBlock(holder) ? holder.parent.name.text : undefined;
}

/** The story files and every module they import, to the end, that `inTree`
 * holds. */
export function importClosure(
  program: ts.Program,
  stories: readonly ts.SourceFile[],
  inTree: (source: ts.SourceFile) => boolean,
): ts.SourceFile[] {
  const checker = program.getTypeChecker();
  const found = [...stories];
  const seen = new Set(found);
  for (const source of found) {
    for (const statement of source.statements) {
      const specifier =
        ts.isImportDeclaration(statement) || ts.isExportDeclaration(statement)
          ? statement.moduleSpecifier
          : undefined;
      const target =
        specifier && checker.getSymbolAtLocation(specifier)?.valueDeclaration;
      if (
        target &&
        ts.isSourceFile(target) &&
        !target.isDeclarationFile &&
        !seen.has(target) &&
        inTree(target)
      ) {
        seen.add(target);
        found.push(target);
      }
    }
  }
  return found;
}

/** Finds every write of a member named play. */
export class PlayWrites {
  private readonly checker: ts.TypeChecker;

  constructor(private readonly program: ts.Program) {
    this.checker = program.getTypeChecker();
  }

  /** Each write of a member named play in the given modules. */
  in(sources: readonly ts.SourceFile[]): ts.Node[] {
    const found: ts.Node[] = [];
    const visit = (node: ts.Node) => {
      if (this.writes(node)) found.push(node);
      ts.forEachChild(node, visit);
    };
    for (const source of sources) visit(source);
    return found;
  }

  private writes(node: ts.Node): boolean {
    if (ts.isCallExpression(node)) return this.writesByCall(node);
    // `for (Open.play of plays)` writes through its head; a declared head binds.
    if (
      (ts.isForOfStatement(node) || ts.isForInStatement(node)) &&
      !ts.isVariableDeclarationList(node.initializer)
    ) {
      return this.writesInto(node.initializer, undefined);
    }
    if (
      !ts.isBinaryExpression(node) ||
      !isAssignment(node.operatorToken.kind)
    ) {
      return false;
    }
    return this.writesInto(node.left, node.right);
  }

  // `value` is undefined inside a destructuring, where any value may land.
  private writesInto(
    left: ts.Expression,
    value: ts.Expression | undefined,
  ): boolean {
    if (
      ts.isArrayLiteralExpression(left) ||
      ts.isObjectLiteralExpression(left)
    ) {
      return targetsOf(left).some((target) =>
        this.writesInto(target, undefined),
      );
    }
    if (ts.isPropertyAccessExpression(left)) {
      return left.name.text === "play" && !this.platform(left.expression);
    }
    if (!ts.isElementAccessExpression(left)) return false;
    const key = left.argumentExpression;
    if (this.namesPlay(key)) return !this.platform(left.expression);
    // A key typed as any string writes a play only with a function. Its target
    // must also be typed with a play, which a map such as a route table is not.
    return (
      mayBePlayKey(key, this.checker) &&
      (value === undefined || this.mayBeFunction(value)) &&
      this.typedWithPlay(left.expression)
    );
  }

  private typedWithPlay(target: ts.Expression): boolean {
    const type = this.checker.getTypeAtLocation(target);
    return (
      (type.flags & ANY_OR_UNKNOWN) !== 0 ||
      (type.getProperty("play") !== undefined && !this.platform(target))
    );
  }

  private writesByCall(call: ts.CallExpression): boolean {
    const [target, ...rest] = call.arguments;
    if (target === undefined || rest.length === 0) return false;
    const kind = this.writer(call.expression, new Set());
    if (kind === undefined || this.platform(target)) return false;
    const [key, value] = rest;
    if (kind === "members")
      return rest.some((source) => this.holdsPlay(source));
    // A broad key writes a play into a target typed with one, as an element
    // write does. A descriptor's value is not read, so define needs no function.
    const broad =
      key !== undefined &&
      mayBePlayKey(key, this.checker) &&
      (kind === "key" || value === undefined || this.mayBeFunction(value)) &&
      this.typedWithPlay(target);
    return key !== undefined && (this.namesPlay(key) || broad);
  }

  // The literal "play", a const holding it, or a union of literals with it.
  private namesPlay(key: ts.Expression): boolean {
    if (keyText(key, this.checker) === "play") return true;
    const type = this.checker.getTypeAtLocation(key);
    return (
      type.isUnion() &&
      type.types.some((part) => part.isStringLiteral() && part.value === "play")
    );
  }

  // An object copied in holds a play when it writes one or its type has one.
  private holdsPlay(source: ts.Expression): boolean {
    const value = unwrap(source);
    if (
      ts.isObjectLiteralExpression(value) &&
      value.properties.some((member) => nameOf(member, this.checker) === "play")
    ) {
      return true;
    }
    return (
      this.checker.getTypeAtLocation(value).getProperty("play") !== undefined
    );
  }

  private mayBeFunction(node: ts.Expression): boolean {
    const type = this.checker.getTypeAtLocation(node);
    return (type.isUnion() ? type.types : [type]).some(
      (part) =>
        (part.flags & ANY_OR_UNKNOWN) !== 0 ||
        part.getCallSignatures().length > 0,
    );
  }

  /** Which way a callee writes members, followed through aliases; undefined
   * for anything but the library's writers. */
  private writer(callee: ts.Expression, seen: Set<ts.Node>): WriterKind {
    const value = unwrap(callee);
    if (ts.isPropertyAccessExpression(value)) {
      if (!WRITERS.has(value.name.text)) return undefined;
      return this.declaredWriter(value.name, seen);
    }
    // `Object[method]` names its writer on the receiver's type, not in the key.
    if (ts.isElementAccessExpression(value)) {
      const name = keyText(value.argumentExpression, this.checker);
      if (name === undefined || !WRITERS.has(name)) return undefined;
      const member = this.checker
        .getTypeAtLocation(value.expression)
        .getProperty(name);
      return this.classify(
        member?.valueDeclaration ?? member?.declarations?.[0],
        seen,
      );
    }
    return ts.isIdentifier(value)
      ? this.declaredWriter(value, seen)
      : undefined;
  }

  private declaredWriter(name: ts.Node, seen: Set<ts.Node>): WriterKind {
    const found = this.checker.getSymbolAtLocation(name);
    const symbol =
      found && found.flags & ts.SymbolFlags.Alias
        ? this.checker.getAliasedSymbol(found)
        : found;
    return this.classify(
      symbol?.valueDeclaration ?? symbol?.declarations?.[0],
      seen,
    );
  }

  private classify(
    declared: ts.Declaration | undefined,
    seen: Set<ts.Node>,
  ): WriterKind {
    if (declared === undefined || seen.has(declared)) return undefined;
    seen.add(declared);
    if (ts.isVariableDeclaration(declared) && declared.initializer) {
      return this.writer(declared.initializer, seen);
    }
    if (ts.isBindingElement(declared)) return this.boundWriter(declared);
    const own = ts.getNameOfDeclaration(declared);
    return own !== undefined &&
      ts.isIdentifier(own) &&
      OWNERS.has(holderOf(declared) ?? "")
      ? WRITERS.get(own.text)
      : undefined;
  }

  // `const { assign } = Object` binds the writer by its own name, from the
  // library's Object or Reflect alone.
  private boundWriter(declared: ts.BindingElement): WriterKind {
    const bound = declared.propertyName ?? declared.name;
    const holder = declared.parent.parent;
    const source =
      ts.isVariableDeclaration(holder) && holder.initializer
        ? unwrap(holder.initializer)
        : undefined;
    return ts.isIdentifier(bound) &&
      WRITERS.has(bound.text) &&
      source !== undefined &&
      this.isLibraryOwner(source)
      ? WRITERS.get(bound.text)
      : undefined;
  }

  private isLibraryOwner(node: ts.Expression): boolean {
    const found = ts.isIdentifier(node)
      ? this.checker.getSymbolAtLocation(node)
      : undefined;
    return (
      found !== undefined &&
      OWNERS.has(found.name) &&
      (found.declarations ?? []).some((declared) =>
        this.program.isSourceFileDefaultLibrary(declared.getSourceFile()),
      )
    );
  }

  // A play the platform declares, as HTMLMediaElement's, is no story's.
  private platform(target: ts.Expression): boolean {
    const play = this.checker.getTypeAtLocation(target).getProperty("play");
    const declarations = play?.declarations ?? [];
    return (
      declarations.length > 0 &&
      declarations.every((declared) =>
        this.program.isSourceFileDefaultLibrary(declared.getSourceFile()),
      )
    );
  }
}
