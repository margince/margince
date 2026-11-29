// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";
import { defaultExportObject } from "./story-title.ts";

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

function nameOf(property: ts.ObjectLiteralElementLike): string | undefined {
  const name = property.name;
  if (name === undefined) return undefined;
  if (ts.isIdentifier(name) || ts.isStringLiteralLike(name)) return name.text;
  if (ts.isComputedPropertyName(name)) {
    const inside = unwrap(name.expression);
    return ts.isStringLiteralLike(inside) ? inside.text : undefined;
  }
  return undefined;
}

/** Whether a node is a `play` member of an object literal, in any spelling. */
export const isPlayProperty = (node: ts.Node): boolean =>
  ts.isObjectLiteralElementLike(node) &&
  ts.isObjectLiteralExpression(node.parent) &&
  nameOf(node) === "play";

/** Whether a node assigns a play after the story, as `Story.play = fn`. */
export const assignsPlay = (node: ts.Node): boolean =>
  ts.isBinaryExpression(node) &&
  node.operatorToken.kind === ts.SyntaxKind.EqualsToken &&
  ts.isPropertyAccessExpression(node.left) &&
  node.left.name.text === "play";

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
      } else if (nameOf(property) === "play") {
        this.reached.add(property);
        return this.memberPlay(property);
      }
    }
    return undefined;
  }

  private spreadPlay(spread: ts.SpreadAssignment): PlayOf | undefined {
    const object = this.object(spread.expression);
    if (typeof object !== "string") return this.playIn(object);
    const type = this.checker.getTypeAtLocation(spread.expression);
    return type.getProperty("play")
      ? unresolved(spread, `spread in from ${object}`)
      : undefined;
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
    return this.declaredPlay(name, this.declared(name));
  }

  private declaredPlay(
    name: ts.Identifier,
    declared: ts.Declaration | undefined,
  ): PlayOf {
    if (declared === undefined) {
      return name.text === "undefined"
        ? NONE
        : unresolved(name, "a name the checker cannot resolve");
    }
    if (ts.isFunctionDeclaration(declared)) {
      return { kind: "function", fn: declared };
    }
    if (ts.isVariableDeclaration(declared) && declared.initializer) {
      const initializer = declared.initializer;
      return this.following(declared, unresolved(name, "a cycle"), () =>
        this.play(initializer),
      );
    }
    if (ts.isParameter(declared)) {
      return unresolved(name, "a parameter, which each caller fills");
    }
    return unresolved(name, `a ${ts.SyntaxKind[declared.kind]}`);
  }

  // `Other.play` reads the play of the story it names; any other member is
  // followed to the property the checker says it is.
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
    const declared = this.declared(access.name);
    if (declared && ts.isPropertyAssignment(declared)) {
      return this.play(declared.initializer);
    }
    if (declared && isPlayFunction(declared)) {
      return { kind: "function", fn: declared };
    }
    return unresolved(access, "a member the checker cannot follow");
  }

  /** The play a story declaration runs; undefined when it holds none. */
  storyPlay(declared: ts.Declaration): PlayOf | undefined {
    if (!ts.isVariableDeclaration(declared) || !declared.initializer) {
      return undefined;
    }
    const value = unwrap(declared.initializer);
    if (ts.isArrowFunction(value) || ts.isFunctionExpression(value)) {
      return undefined;
    }
    const object = this.object(value);
    if (typeof object !== "string") return this.playIn(object);
    return unresolved(declared, `a story built from ${object}`);
  }

  /** Every story a CSF module exports, each with the play it runs. A story
   * with no play of its own runs the one its meta holds. */
  stories(source: ts.SourceFile): StoryPlay[] {
    const module = this.checker.getSymbolAtLocation(source);
    if (module === undefined) return [];
    const meta = defaultExportObject(source);
    const metaPlay = (meta && this.playIn(meta)) ?? NONE;
    const isStory = storyFilter(meta);
    return this.checker.getExportsOfModule(module).flatMap((exported) => {
      const named =
        exported.flags & ts.SymbolFlags.Alias
          ? this.checker.getAliasedSymbol(exported)
          : exported;
      const declared = named.valueDeclaration;
      if (declared === undefined || !isStory(exported.name)) return [];
      const play = this.storyPlay(declared) ?? metaPlay;
      return [{ story: exported.name, at: declared, play }];
    });
  }
}

// CSF's own rule: every named export is a story, but for the names the meta's
// includeStories and excludeStories leave out.
function storyFilter(
  meta: ts.ObjectLiteralExpression | undefined,
): (name: string) => boolean {
  const listed = (key: string) => {
    const property = meta?.properties.find((member) => nameOf(member) === key);
    return property && ts.isPropertyAssignment(property)
      ? matcherOf(unwrap(property.initializer))
      : undefined;
  };
  const include = listed("includeStories");
  const exclude = listed("excludeStories");
  return (name) =>
    name !== "default" &&
    name !== "__namedExportsOrder" &&
    (include?.(name) ?? true) &&
    !(exclude?.(name) ?? false);
}

function matcherOf(value: ts.Expression): (name: string) => boolean {
  if (ts.isRegularExpressionLiteral(value)) {
    const [, body = "", flags = ""] = /^\/(.*)\/(\w*)$/s.exec(value.text) ?? [];
    const pattern = new RegExp(body, flags);
    return (name) => pattern.test(name);
  }
  const names = ts.isArrayLiteralExpression(value)
    ? value.elements.filter(ts.isStringLiteralLike).map((item) => item.text)
    : [];
  return (name) => names.includes(name);
}
