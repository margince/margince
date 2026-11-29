// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";

// How a member named play is spelled. The walk that follows a story's play
// and the check that refuses a later write read a key the same way.

export function unwrap(node: ts.Expression): ts.Expression {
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

export const isAssignment = (kind: ts.SyntaxKind) =>
  kind >= ts.SyntaxKind.FirstAssignment && kind <= ts.SyntaxKind.LastAssignment;

export const ANY_OR_UNKNOWN = ts.TypeFlags.Any | ts.TypeFlags.Unknown;

/** The text a key expression stands for: a literal, or a const the checker
 * types as one string. */
export function keyText(
  key: ts.Expression,
  checker: ts.TypeChecker | undefined,
): string | undefined {
  const inside = unwrap(key);
  if (ts.isStringLiteralLike(inside)) return inside.text;
  const type = checker?.getTypeAtLocation(inside);
  return type?.isStringLiteral() ? type.value : undefined;
}

/** Whether a key, typed as any string or as a union that holds "play", may
 * be `play`. */
export function mayBePlayKey(
  key: ts.Expression,
  checker: ts.TypeChecker,
): boolean {
  const type = checker.getTypeAtLocation(key);
  return (type.isUnion() ? type.types : [type]).some(
    (part) =>
      (part.flags & (ts.TypeFlags.String | ANY_OR_UNKNOWN)) !== 0 ||
      (part.isStringLiteral() && part.value === "play"),
  );
}

/** The name an object literal member is written under, as far as the checker
 * can name it. */
export function nameOf(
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
