// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import ts from "typescript";

const below = new WeakMap<ts.Node, readonly ts.Node[]>();

export function descendants(root: ts.Node): readonly ts.Node[] {
  const known = below.get(root);
  if (known) return known;
  const out: ts.Node[] = [];
  const visit = (n: ts.Node) => {
    out.push(n);
    ts.forEachChild(n, visit);
  };
  ts.forEachChild(root, visit);
  below.set(root, out);
  return out;
}
