// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";
import { isAssignment, unwrap } from "./story-play-keys.ts";

// The values code may hand on: what an expression picks between, what a
// function returns, and which names an assignment writes. The walk that
// follows a story's play reads each of these the same way.

const LOGICAL = new Set([
  ts.SyntaxKind.AmpersandAmpersandToken,
  ts.SyntaxKind.BarBarToken,
  ts.SyntaxKind.QuestionQuestionToken,
]);

/** The values an expression may evaluate to, when it picks between them. */
export function branchesOf(value: ts.Expression): ts.Expression[] | undefined {
  if (ts.isConditionalExpression(value)) {
    return [value.whenTrue, value.whenFalse];
  }
  return ts.isBinaryExpression(value) && LOGICAL.has(value.operatorToken.kind)
    ? [value.left, value.right]
    : undefined;
}

// Whether a statement always leaves its function. What this cannot read
// counts as falling through, so a missed path reads as no value, never as none.
function exits(statement: ts.Statement | undefined): boolean {
  if (statement === undefined) return false;
  if (ts.isReturnStatement(statement) || ts.isThrowStatement(statement)) {
    return true;
  }
  if (ts.isBlock(statement)) {
    return exits(statement.statements[statement.statements.length - 1]);
  }
  if (ts.isTryStatement(statement)) {
    const handled =
      statement.catchClause === undefined || exits(statement.catchClause.block);
    return (
      (exits(statement.tryBlock) && handled) ||
      (statement.finallyBlock !== undefined && exits(statement.finallyBlock))
    );
  }
  if (ts.isSwitchStatement(statement)) return switchExits(statement);
  return (
    ts.isIfStatement(statement) &&
    exits(statement.thenStatement) &&
    exits(statement.elseStatement)
  );
}

// A switch leaves when it has a default and every clause with statements
// leaves. An empty clause falls into the next, so the last may not be empty.
function switchExits(statement: ts.SwitchStatement): boolean {
  const clauses = statement.caseBlock.clauses;
  const last = clauses[clauses.length - 1];
  return (
    clauses.some(ts.isDefaultClause) &&
    last !== undefined &&
    last.statements.length > 0 &&
    clauses.every(
      (clause) =>
        clause.statements.length === 0 ||
        (!breaksOut(clause) &&
          exits(clause.statements[clause.statements.length - 1])),
    )
  );
}

// A break for this switch, or any labeled one, carries on past it. A loop or
// switch nested inside owns its own unlabeled breaks.
function breaksOut(clause: ts.CaseOrDefaultClause): boolean {
  let found = false;
  const visit = (node: ts.Node, nested: boolean) => {
    if (found || ts.isFunctionLike(node) || ts.isClassLike(node)) return;
    if (ts.isBreakStatement(node) && (node.label || !nested)) found = true;
    const inner =
      nested ||
      ts.isIterationStatement(node, false) ||
      ts.isSwitchStatement(node);
    ts.forEachChild(node, (child) => visit(child, inner));
  };
  for (const statement of clause.statements) visit(statement, false);
  return found;
}

/** The values a block returns, inner functions left out. A bare `return`,
 * or an end the body may reach, returns undefined. */
export function returnsOf(body: ts.Block): (ts.Expression | undefined)[] {
  const found: (ts.Expression | undefined)[] = [];
  const visit = (node: ts.Node) => {
    if (ts.isFunctionLike(node) || ts.isClassLike(node)) return;
    if (ts.isReturnStatement(node)) found.push(node.expression);
    // A finally that always leaves replaces what its try and catch return.
    const last = ts.isTryStatement(node) ? node.finallyBlock : undefined;
    if (last !== undefined && exits(last)) {
      ts.forEachChild(last, visit);
      return;
    }
    ts.forEachChild(node, visit);
  };
  ts.forEachChild(body, visit);
  if (!exits(body)) found.push(undefined);
  return found;
}

/** The names a statement writes: an assignment's left side, a destructuring's
 * too, and the expression head of a for-of or for-in loop. */
export function writtenNames(node: ts.Node): ts.Identifier[] {
  if (ts.isBinaryExpression(node) && isAssignment(node.operatorToken.kind)) {
    return assignedNames(node.left);
  }
  const loop = ts.isForOfStatement(node) || ts.isForInStatement(node);
  return loop && !ts.isVariableDeclarationList(node.initializer)
    ? assignedNames(node.initializer)
    : [];
}

/** The names an assignment's left side writes, a destructuring's too. */
export function assignedNames(left: ts.Expression): ts.Identifier[] {
  const value = unwrap(left);
  if (ts.isIdentifier(value)) return [value];
  if (ts.isArrayLiteralExpression(value)) {
    return value.elements.flatMap((item) =>
      assignedNames(ts.isSpreadElement(item) ? item.expression : item),
    );
  }
  if (!ts.isObjectLiteralExpression(value)) return [];
  return value.properties.flatMap((member) => {
    if (ts.isPropertyAssignment(member))
      return assignedNames(member.initializer);
    if (ts.isShorthandPropertyAssignment(member)) return [member.name];
    return ts.isSpreadAssignment(member)
      ? assignedNames(member.expression)
      : [];
  });
}
