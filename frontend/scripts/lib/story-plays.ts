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
  | Readonly<{ kind: "function"; fns: readonly PlayFunction[] }>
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

const LOGICAL = new Set([
  ts.SyntaxKind.AmpersandAmpersandToken,
  ts.SyntaxKind.BarBarToken,
  ts.SyntaxKind.QuestionQuestionToken,
]);

/** The values an expression may evaluate to, when it picks between them. */
function branchesOf(value: ts.Expression): ts.Expression[] | undefined {
  if (ts.isConditionalExpression(value)) {
    return [value.whenTrue, value.whenFalse];
  }
  return ts.isBinaryExpression(value) && LOGICAL.has(value.operatorToken.kind)
    ? [value.left, value.right]
    : undefined;
}

const runs = (fn: PlayFunction): PlayOf => ({ kind: "function", fns: [fn] });

/**
 * One play over the branches a value picks between. Every branch must run a
 * function, or none may; each function is then checked on its own.
 */
function merged(
  plays: readonly (PlayOf | undefined)[],
  at: ts.Node,
  what?: string,
): PlayOf | undefined {
  const unread = plays.find((play) => play?.kind === "unresolved");
  if (unread) return unread;
  const fns = plays.flatMap((play) =>
    play?.kind === "function" ? play.fns : [],
  );
  if (fns.length === 0) return undefined;
  return plays.every((play) => play?.kind === "function")
    ? { kind: "function", fns: [...new Set(fns)] }
    : unresolved(
        at,
        `${what === undefined ? "" : `${what} `}a value that picks between a play and none`,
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

// The name a call is made by: `f` in `f()` and in `kit.f()`.
const calleeName = (call: ts.CallExpression): ts.Node =>
  ts.isPropertyAccessExpression(call.expression)
    ? call.expression.name
    : call.expression;

// The methods that write a property by name: `Object.defineProperty` and
// `Reflect.defineProperty`, under any alias the checker sees through.
const DEFINERS = new Set(["ObjectConstructor", "Reflect"]);

/** Follows each story of a module to its play. It keeps every play member it
 * passed, so a census can name the ones nothing reached. */
export class StoryPlays {
  readonly reached = new Set<ts.Node>();
  readonly unread: Unread[] = [];
  // Every object and declaration a story or meta reaches, so a later write of
  // a play onto one is seen wherever it is declared.
  private readonly touched = new Set<ts.Node>();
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

  /** The values the function a call runs returns; undefined with no body. */
  private returns(call: ts.CallExpression): ts.Expression[] | undefined {
    const declared = this.checker.getResolvedSignature(call)?.declaration;
    if (!declared || !isPlayFunction(declared) || !declared.body) {
      return undefined;
    }
    return ts.isBlock(declared.body)
      ? returnsOf(declared.body)
      : [declared.body];
  }

  /** The expression a value is written as, followed through consts and a
   * call that returns one value. Each step goes in `steps`. */
  private written(
    node: ts.Expression,
    steps: Set<ts.Node> = this.touched,
  ): ts.Expression {
    const value = unwrap(node);
    steps.add(value);
    if (ts.isCallExpression(value)) {
      const values = this.returns(value);
      const [only] = values ?? [];
      if (values?.length !== 1 || only === undefined) return value;
      return this.following(value, value, () => this.written(only, steps));
    }
    if (!ts.isIdentifier(value)) return value;
    const declared = this.declared(value);
    const initializer =
      declared && ts.isVariableDeclaration(declared)
        ? declared.initializer
        : undefined;
    if (declared !== undefined) steps.add(declared);
    if (declared === undefined || initializer === undefined) return value;
    return this.following(declared, value, () =>
      this.written(initializer, steps),
    );
  }

  /** The object literal an expression stands for, or why it cannot be read. */
  object(node: ts.Expression): ts.ObjectLiteralExpression | string {
    const value = this.written(node);
    if (ts.isObjectLiteralExpression(value)) return value;
    if (ts.isCallExpression(value)) return "a call that returns no one value";
    return ts.isIdentifier(value)
      ? "a name with no value written"
      : `a ${ts.SyntaxKind[value.kind]}`;
  }

  /** The play an object literal holds, the last one written winning;
   * undefined when it holds none. */
  playIn(object: ts.ObjectLiteralExpression): PlayOf | undefined {
    this.touched.add(object);
    for (const property of [...object.properties].reverse()) {
      if (ts.isSpreadAssignment(property)) {
        const spread = this.valuePlay(
          property.expression,
          property,
          "spread in from",
        );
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

  private mayBePlay(property: ts.ObjectLiteralElementLike): boolean {
    const name = property.name;
    return (
      name !== undefined &&
      ts.isComputedPropertyName(name) &&
      this.mayBePlayKey(name.expression)
    );
  }

  // A key typed as any string, or as a union that holds "play", may be `play`.
  private mayBePlayKey(key: ts.Expression): boolean {
    const type = this.checker.getTypeAtLocation(key);
    return (type.isUnion() ? type.types : [type]).some(
      (part) =>
        (part.flags & (ts.TypeFlags.String | ANY_OR_UNKNOWN)) !== 0 ||
        (part.isStringLiteral() && part.value === "play"),
    );
  }

  /**
   * The play the object an expression stands for holds, `what` naming it
   * when it cannot be read. A value that picks between objects, or a call
   * that returns more than one, is followed branch by branch.
   */
  private valuePlay(
    node: ts.Expression,
    at: ts.Node,
    what: string,
  ): PlayOf | undefined {
    const value = this.written(node);
    const branches =
      branchesOf(value) ??
      (ts.isCallExpression(value) ? this.returns(value) : undefined);
    if (branches !== undefined && branches.length > 0) {
      return this.following(value, unresolved(at, `${what} a cycle`), () =>
        merged(
          branches.map((branch) => this.valuePlay(branch, at, what)),
          at,
          what,
        ),
      );
    }
    if (ts.isObjectLiteralExpression(value)) return this.playIn(value);
    const why = this.filledByCaller(value);
    if (why !== undefined) return unresolved(at, `${what} ${why}`);
    return this.mayHoldPlay(value)
      ? unresolved(at, `${what} ${this.object(value)}`)
      : undefined;
  }

  // A parameter, or a value typed by a type parameter, is whatever a caller
  // passes, so its type cannot say it holds no play.
  private filledByCaller(value: ts.Expression): string | undefined {
    const declared = ts.isIdentifier(value) ? this.declared(value) : undefined;
    if (declared && ts.isParameter(declared)) {
      return "a parameter, which each caller fills";
    }
    const type = this.checker.getTypeAtLocation(value);
    const parts = type.isUnionOrIntersection() ? type.types : [type];
    return parts.some((part) => part.flags & ts.TypeFlags.TypeParameter)
      ? "a value typed by a type parameter"
      : undefined;
  }

  // A value the rule cannot read may still carry a play: a branch of its type
  // says so, and any or unknown says nothing.
  private mayHoldPlay(node: ts.Expression): boolean {
    const type = this.checker.getTypeAtLocation(node);
    return (type.isUnion() ? type.types : [type]).some(
      (part) =>
        (part.flags & ANY_OR_UNKNOWN) !== 0 || !!part.getProperty("play"),
    );
  }

  /**
   * Writes of a play after the fact onto anything a story or meta reaches:
   * an assignment, a key that may be `play`, or a define call. It reads the
   * story files and every module that holds a node a story reached.
   */
  lateWrites(stories: readonly ts.SourceFile[]): ts.Node[] {
    const sources = new Set(stories);
    for (const node of this.touched) {
      const source = node.getSourceFile();
      if (!source.isDeclarationFile) sources.add(source);
    }
    this.scanned = [...sources];
    this.callers = undefined;
    const found: ts.Node[] = [];
    const visit = (node: ts.Node) => {
      if (this.writesPlay(node)) found.push(node);
      ts.forEachChild(node, visit);
    };
    for (const source of this.scanned) visit(source);
    return found;
  }

  private writesPlay(node: ts.Node): boolean {
    if (ts.isCallExpression(node)) return this.definesPlay(node);
    if (
      !ts.isBinaryExpression(node) ||
      !isAssignment(node.operatorToken.kind)
    ) {
      return false;
    }
    const left = node.left;
    if (ts.isPropertyAccessExpression(left)) {
      return left.name.text === "play" && this.reaches(left.expression);
    }
    if (!ts.isElementAccessExpression(left)) return false;
    // A key that is not "play" itself writes a play only with a function.
    const exact = keyText(left.argumentExpression, this.checker) === "play";
    return (
      (exact ||
        (this.mayBePlayKey(left.argumentExpression) &&
          this.mayBeFunction(node.right))) &&
      this.reaches(left.expression)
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

  // The cheap tests go first: this runs on every call in every file read.
  private definesPlay(call: ts.CallExpression): boolean {
    const [target, key] = call.arguments;
    if (target === undefined || key === undefined) return false;
    const literal = unwrap(key);
    if (ts.isStringLiteralLike(literal) && literal.text !== "play") {
      return false;
    }
    return this.reaches(target) && this.mayBePlayKey(key) && this.defines(call);
  }

  private defines(call: ts.CallExpression): boolean {
    const declared = this.checker.getResolvedSignature(call)?.declaration;
    if (!declared || ts.isJSDocSignature(declared)) return false;
    const holder = declared.parent;
    const holderName =
      (ts.isInterfaceDeclaration(holder) || ts.isModuleBlock(holder)) &&
      (ts.isModuleBlock(holder) ? holder.parent.name : holder.name);
    return (
      declared.name !== undefined &&
      ts.isIdentifier(declared.name) &&
      declared.name.text === "defineProperty" &&
      holderName !== false &&
      DEFINERS.has(holderName.text)
    );
  }

  // Whether a write's target is, through consts, imports, a list or the
  // parameter a story is passed to, a value some story or meta reached.
  private reaches(target: ts.Expression, seen = new Set<ts.Node>()): boolean {
    const steps = new Set<ts.Node>();
    const value = this.written(target, steps);
    if ([...steps].some((step) => this.touched.has(step))) return true;
    if (ts.isArrayLiteralExpression(value)) {
      return value.elements.some(
        (item) =>
          !ts.isOmittedExpression(item) &&
          this.reaches(ts.isSpreadElement(item) ? item.expression : item, seen),
      );
    }
    const declared = ts.isIdentifier(value) ? this.declared(value) : undefined;
    if (!declared || !ts.isParameter(declared) || seen.has(declared)) {
      return false;
    }
    seen.add(declared);
    return this.passedIn(declared, seen);
  }

  /** Whether a story reaches a parameter. It does as the argument in its
   * place in a call, or as the list a callback is called over. */
  private passedIn(
    parameter: ts.ParameterDeclaration,
    seen: Set<ts.Node>,
  ): boolean {
    const fn = parameter.parent;
    const at = fn.parameters.indexOf(parameter);
    const holder = fn.parent;
    if (
      ts.isCallExpression(holder) &&
      holder.arguments.some((argument: ts.Node) => argument === fn)
    ) {
      const callee = holder.expression;
      return (
        ts.isPropertyAccessExpression(callee) &&
        this.reaches(callee.expression, seen)
      );
    }
    return this.callsOf(fn).some((call) => {
      const argument = call.arguments[at];
      return argument !== undefined && this.reaches(argument, seen);
    });
  }

  // The scanned files' calls by callee name, built the first time a write
  // through a parameter needs them.
  private scanned: readonly ts.SourceFile[] = [];
  private callers: Map<string, ts.CallExpression[]> | undefined;

  private callsOf(fn: ts.SignatureDeclaration): ts.CallExpression[] {
    const holder = fn.parent;
    const name =
      fn.name ?? (ts.isVariableDeclaration(holder) ? holder.name : undefined);
    if (name === undefined || !ts.isIdentifier(name)) return [];
    const target = this.declared(name);
    return (this.callIndex().get(name.text) ?? []).filter(
      (call) => this.declared(calleeName(call)) === target,
    );
  }

  private callIndex(): Map<string, ts.CallExpression[]> {
    if (this.callers) return this.callers;
    const index = new Map<string, ts.CallExpression[]>();
    const visit = (node: ts.Node) => {
      if (ts.isCallExpression(node)) {
        const name = calleeName(node).getText();
        index.set(name, [...(index.get(name) ?? []), node]);
      }
      ts.forEachChild(node, visit);
    };
    for (const source of this.scanned) visit(source);
    this.callers = index;
    return index;
  }

  private memberPlay(property: ts.ObjectLiteralElementLike): PlayOf {
    if (ts.isMethodDeclaration(property)) return runs(property);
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
      return runs(value);
    }
    if (ts.isIdentifier(value)) return this.named(value);
    if (ts.isPropertyAccessExpression(value)) return this.member(value);
    const branches =
      branchesOf(value) ??
      (ts.isCallExpression(value) ? this.returns(value) : undefined);
    if (branches === undefined || branches.length === 0) {
      return unresolved(
        value,
        ts.isCallExpression(value)
          ? "a call that returns no function"
          : `a ${ts.SyntaxKind[value.kind]}`,
      );
    }
    return this.following(
      value,
      unresolved(value, "a cycle"),
      () =>
        merged(
          branches.map((branch) => this.play(branch)),
          value,
        ) ?? NONE,
    );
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
    if (isPlayFunction(declared)) return runs(declared);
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
    this.touched.add(declared);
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
    const value = this.written(declared.initializer);
    if (ts.isArrowFunction(value) || ts.isFunctionExpression(value)) {
      return undefined;
    }
    return this.valuePlay(value, declared, "a story built from");
  }

  /** The meta a module default-exports, followed like a story, and its play. */
  private meta(exports: readonly ts.Symbol[]): Readonly<{
    object: ts.ObjectLiteralExpression | undefined;
    play: PlayOf;
  }> {
    const exported = exports.find((symbol) => symbol.name === "default");
    const declared = exported && this.aliased(exported).declarations?.[0];
    if (declared === undefined) return { object: undefined, play: NONE };
    this.touched.add(declared);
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
    const play = this.valuePlay(value, declared, "a meta built from") ?? NONE;
    return { object: typeof object === "string" ? undefined : object, play };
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
