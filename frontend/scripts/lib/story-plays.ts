// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";

// Which function each story's play runs. The checker follows a name, a spread,
// a factory call or an import to the function. So a play many stories share is
// one function, with one first line to tag.

export type PlayFunction =
  | ts.ArrowFunction
  | ts.FunctionExpression
  | ts.FunctionDeclaration
  | ts.MethodDeclaration;

export type PlayOf =
  | Readonly<{ kind: "none" }>
  | Readonly<{ kind: "function"; fn: PlayFunction }>
  | Readonly<{ kind: "unresolved"; at: ts.Node; why: string }>;

export type StoryPlay = Readonly<{ story: string; at: ts.Node; play: PlayOf }>;

/** A part of a module the rule could not read, and why. */
export type Unread = Readonly<{ at: ts.Node; why: string }>;

const NONE: PlayOf = { kind: "none" };
const unresolved = (at: ts.Node, why: string): PlayOf => ({
  kind: "unresolved",
  at,
  why,
});

function unwrap(node: ts.Expression): ts.Expression {
  let value = node;
  while (
    ts.isParenthesizedExpression(value) ||
    ts.isSatisfiesExpression(value) ||
    ts.isAsExpression(value) ||
    ts.isNonNullExpression(value) ||
    ts.isTypeAssertionExpression(value)
  ) {
    value = value.expression;
  }
  return value;
}

const isPlayFunction = (node: ts.Node): node is PlayFunction =>
  ts.isArrowFunction(node) ||
  ts.isFunctionExpression(node) ||
  ts.isFunctionDeclaration(node) ||
  ts.isMethodDeclaration(node);

const ANY_OR_UNKNOWN = ts.TypeFlags.Any | ts.TypeFlags.Unknown;

/** The text a key expression stands for: a literal, or a const the checker
 * types as one string. */
function keyText(
  key: ts.Expression,
  checker: ts.TypeChecker | undefined,
): string | undefined {
  const inside = unwrap(key);
  if (ts.isStringLiteralLike(inside)) return inside.text;
  const type = checker?.getTypeAtLocation(inside);
  return type?.isStringLiteral() ? type.value : undefined;
}

function nameOf(
  property: ts.ObjectLiteralElementLike,
  checker?: ts.TypeChecker,
): string | undefined {
  const name = property.name;
  if (name === undefined) return undefined;
  if (ts.isIdentifier(name) || ts.isStringLiteralLike(name)) return name.text;
  return ts.isComputedPropertyName(name)
    ? keyText(name.expression, checker)
    : undefined;
}

/** Whether a node is a `play` member of an object literal, in any spelling
 * the checker can name. */
export const isPlayProperty = (node: ts.Node, checker?: ts.TypeChecker) =>
  ts.isObjectLiteralElementLike(node) &&
  ts.isObjectLiteralExpression(node.parent) &&
  nameOf(node, checker) === "play";

const isAssignment = (kind: ts.SyntaxKind) =>
  kind >= ts.SyntaxKind.FirstAssignment && kind <= ts.SyntaxKind.LastAssignment;

/** Whether a node assigns a play after the story: `Story.play = fn`, with
 * `["play"]` or any assignment operator. */
export function assignsPlay(node: ts.Node, checker?: ts.TypeChecker): boolean {
  if (!ts.isBinaryExpression(node) || !isAssignment(node.operatorToken.kind)) {
    return false;
  }
  const target = node.left;
  if (ts.isPropertyAccessExpression(target)) return target.name.text === "play";
  return (
    ts.isElementAccessExpression(target) &&
    keyText(target.argumentExpression, checker) === "play"
  );
}

/** The values a block returns, inner functions left out. */
function returnsOf(body: ts.Block): ts.Expression[] {
  const found: ts.Expression[] = [];
  const visit = (node: ts.Node) => {
    if (isPlayFunction(node) || ts.isClassLike(node)) return;
    if (ts.isReturnStatement(node) && node.expression) {
      found.push(node.expression);
    }
    ts.forEachChild(node, visit);
  };
  ts.forEachChild(body, visit);
  return found;
}

/** Follows each story of a module to its play. It keeps every play member it
 * passed, so a census can name the ones nothing reached. */
export class StoryPlays {
  readonly reached = new Set<ts.Node>();
  readonly unread: Unread[] = [];
  // The nodes being followed now; one met again is a cycle.
  private readonly open = new Set<ts.Node>();

  constructor(private readonly checker: ts.TypeChecker) {}

  private following<T>(node: ts.Node, cycle: T, work: () => T): T {
    if (this.open.has(node)) return cycle;
    this.open.add(node);
    try {
      return work();
    } finally {
      this.open.delete(node);
    }
  }

  private declared(node: ts.Node): ts.Declaration | undefined {
    const found = this.checker.getSymbolAtLocation(node);
    const named =
      found && found.flags & ts.SymbolFlags.Alias
        ? this.checker.getAliasedSymbol(found)
        : found;
    return named?.valueDeclaration ?? named?.declarations?.[0];
  }

  /** The one value the function a call runs returns, if it has one. */
  private returned(call: ts.CallExpression): ts.Expression | undefined {
    const declared = this.checker.getResolvedSignature(call)?.declaration;
    if (!declared || !isPlayFunction(declared) || !declared.body) {
      return undefined;
    }
    if (!ts.isBlock(declared.body)) return declared.body;
    const values = returnsOf(declared.body);
    return values.length === 1 ? values[0] : undefined;
  }

  /** The object literal an expression stands for, or why it cannot be read. */
  object(node: ts.Expression): ts.ObjectLiteralExpression | string {
    const value = unwrap(node);
    if (ts.isObjectLiteralExpression(value)) return value;
    if (ts.isCallExpression(value)) {
      const result = this.returned(value);
      if (result === undefined) return "a call that returns no one value";
      return this.following(value, "a cycle", () => this.object(result));
    }
    if (!ts.isIdentifier(value)) return `a ${ts.SyntaxKind[value.kind]}`;
    const declared = this.declared(value);
    const initializer =
      declared && ts.isVariableDeclaration(declared)
        ? declared.initializer
        : undefined;
    if (initializer === undefined) return "a name with no value written";
    return this.following(declared ?? value, "a cycle", () =>
      this.object(initializer),
    );
  }

  /** The play an object literal holds, the last one written winning;
   * undefined when it holds none. */
  playIn(object: ts.ObjectLiteralExpression): PlayOf | undefined {
    for (const property of [...object.properties].reverse()) {
      if (ts.isSpreadAssignment(property)) {
        const spread = this.spreadPlay(property);
        if (spread !== undefined) return spread;
      } else if (nameOf(property, this.checker) === "play") {
        this.reached.add(property);
        return this.memberPlay(property);
      } else if (this.mayBePlay(property)) {
        return unresolved(property, "a computed key the checker cannot name");
      }
    }
    return undefined;
  }

  // A computed key typed as any string may be `play`.
  private mayBePlay(property: ts.ObjectLiteralElementLike): boolean {
    const name = property.name;
    if (name === undefined || !ts.isComputedPropertyName(name)) return false;
    const type = this.checker.getTypeAtLocation(name.expression);
    return (type.flags & (ts.TypeFlags.String | ANY_OR_UNKNOWN)) !== 0;
  }

  private spreadPlay(spread: ts.SpreadAssignment): PlayOf | undefined {
    const object = this.object(spread.expression);
    if (typeof object !== "string") return this.playIn(object);
    return this.mayHoldPlay(spread.expression)
      ? unresolved(spread, `spread in from ${object}`)
      : undefined;
  }

  // A value the rule cannot read may still carry a play: its type says so,
  // and any or unknown says nothing.
  private mayHoldPlay(node: ts.Expression): boolean {
    const type = this.checker.getTypeAtLocation(node);
    return (type.flags & ANY_OR_UNKNOWN) !== 0 || !!type.getProperty("play");
  }

  private memberPlay(property: ts.ObjectLiteralElementLike): PlayOf {
    if (ts.isMethodDeclaration(property)) {
      return { kind: "function", fn: property };
    }
    if (ts.isShorthandPropertyAssignment(property)) {
      const value = this.checker.getShorthandAssignmentValueSymbol(property);
      return this.declaredPlay(property.name, value?.valueDeclaration);
    }
    if (ts.isPropertyAssignment(property)) {
      return this.play(property.initializer);
    }
    return unresolved(property, "an accessor");
  }

  /** The function an expression a story names as its play stands for. */
  play(node: ts.Expression): PlayOf {
    const value = unwrap(node);
    if (ts.isArrowFunction(value) || ts.isFunctionExpression(value)) {
      return { kind: "function", fn: value };
    }
    if (ts.isIdentifier(value)) return this.named(value);
    if (ts.isPropertyAccessExpression(value)) return this.member(value);
    if (ts.isCallExpression(value)) {
      const result = this.returned(value);
      if (result === undefined) {
        return unresolved(value, "a call that returns no one function");
      }
      return this.following(value, unresolved(value, "a cycle"), () =>
        this.play(result),
      );
    }
    return unresolved(value, `a ${ts.SyntaxKind[value.kind]}`);
  }

  private named(name: ts.Identifier): PlayOf {
    const declared = this.declared(name);
    if (declared === undefined && name.text === "undefined") return NONE;
    return this.declaredPlay(name, declared);
  }

  private declaredPlay(
    at: ts.Node,
    declared: ts.Declaration | undefined,
  ): PlayOf {
    if (declared === undefined) {
      return unresolved(at, "a name the checker cannot resolve");
    }
    if (isPlayFunction(declared)) return { kind: "function", fn: declared };
    const value =
      ts.isVariableDeclaration(declared) || ts.isPropertyAssignment(declared)
        ? declared.initializer
        : undefined;
    if (value !== undefined) {
      return this.following(declared, unresolved(at, "a cycle"), () =>
        this.play(value),
      );
    }
    if (ts.isParameter(declared)) {
      return unresolved(at, "a parameter, which each caller fills");
    }
    return unresolved(at, `a ${ts.SyntaxKind[declared.kind]}`);
  }

  // `Other.play` reads the play of the story it names. Any other member,
  // a namespace import's too, is followed to what the checker says it is.
  private member(access: ts.PropertyAccessExpression): PlayOf {
    if (access.name.text === "play") {
      const object = this.object(access.expression);
      if (typeof object !== "string") {
        return this.following(
          object,
          unresolved(access, "a cycle"),
          () => this.playIn(object) ?? NONE,
        );
      }
    }
    return this.declaredPlay(access, this.declared(access.name));
  }

  /** The play a story declaration runs; undefined when it holds none. */
  storyPlay(declared: ts.Declaration): PlayOf | undefined {
    if (ts.isFunctionDeclaration(declared)) return undefined;
    if (ts.isBindingElement(declared)) {
      return unresolved(declared, "a story bound by destructuring");
    }
    if (!ts.isVariableDeclaration(declared)) {
      return unresolved(
        declared,
        `a story declared as a ${ts.SyntaxKind[declared.kind]}`,
      );
    }
    if (declared.initializer === undefined) return undefined;
    const value = unwrap(declared.initializer);
    if (ts.isArrowFunction(value) || ts.isFunctionExpression(value)) {
      return undefined;
    }
    const object = this.object(value);
    if (typeof object !== "string") return this.playIn(object);
    return this.mayHoldPlay(value)
      ? unresolved(declared, `a story built from ${object}`)
      : undefined;
  }

  /** The meta a module default-exports, followed like a story, and its play. */
  private meta(exports: readonly ts.Symbol[]): Readonly<{
    object: ts.ObjectLiteralExpression | undefined;
    play: PlayOf;
  }> {
    const exported = exports.find((symbol) => symbol.name === "default");
    const declared = exported && this.aliased(exported).declarations?.[0];
    if (declared === undefined) return { object: undefined, play: NONE };
    const value = ts.isExportAssignment(declared)
      ? declared.expression
      : ts.isVariableDeclaration(declared)
        ? (declared.initializer ?? declared.name)
        : undefined;
    if (
      value === undefined ||
      ts.isObjectBindingPattern(value) ||
      ts.isArrayBindingPattern(value)
    ) {
      return { object: undefined, play: NONE };
    }
    const object = this.object(value);
    if (typeof object !== "string") {
      return { object, play: this.playIn(object) ?? NONE };
    }
    const play = this.mayHoldPlay(value)
      ? unresolved(declared, `a meta built from ${object}`)
      : NONE;
    return { object: undefined, play };
  }

  private aliased(symbol: ts.Symbol): ts.Symbol {
    return symbol.flags & ts.SymbolFlags.Alias
      ? this.checker.getAliasedSymbol(symbol)
      : symbol;
  }

  /** Every story a CSF module exports, each with the play it runs. Storybook
   * runs the meta's play for a story whose own play is missing or undefined. */
  stories(source: ts.SourceFile): StoryPlay[] {
    const module = this.checker.getSymbolAtLocation(source);
    if (module === undefined) return [];
    const exports = this.checker.getExportsOfModule(module);
    const meta = this.meta(exports);
    const isStory = this.storyFilter(meta.object);
    return exports.flatMap((exported) => {
      const declared = this.aliased(exported).valueDeclaration;
      if (declared === undefined || !isStory(exported.name)) return [];
      const own = this.storyPlay(declared);
      const play = own === undefined || own.kind === "none" ? meta.play : own;
      return [{ story: exported.name, at: declared, play }];
    });
  }

  // CSF's own rule: every named export is a story, but for the names the
  // meta's includeStories and excludeStories leave out.
  private storyFilter(
    meta: ts.ObjectLiteralExpression | undefined,
  ): (name: string) => boolean {
    const listed = (key: string) => {
      const property = meta?.properties.find(
        (member) => nameOf(member, this.checker) === key,
      );
      if (property === undefined) return undefined;
      const matcher = ts.isPropertyAssignment(property)
        ? matcherOf(unwrap(property.initializer))
        : undefined;
      if (matcher === undefined) {
        this.unread.push({
          at: property,
          why: `its ${key} is no list of names and no regex`,
        });
      }
      return matcher;
    };
    const include = listed("includeStories");
    const exclude = listed("excludeStories");
    return (name) =>
      name !== "default" &&
      name !== "__namedExportsOrder" &&
      (include?.(name) ?? true) &&
      !(exclude?.(name) ?? false);
  }
}

function matcherOf(
  value: ts.Expression,
): ((name: string) => boolean) | undefined {
  if (ts.isRegularExpressionLiteral(value)) {
    const [, body = "", flags = ""] = /^\/(.*)\/(\w*)$/s.exec(value.text) ?? [];
    const pattern = new RegExp(body, flags);
    return (name) => pattern.test(name);
  }
  if (!ts.isArrayLiteralExpression(value)) return undefined;
  const names = value.elements.filter(ts.isStringLiteralLike);
  if (names.length !== value.elements.length) return undefined;
  const texts = names.map((item) => item.text);
  return (name) => texts.includes(name);
}
