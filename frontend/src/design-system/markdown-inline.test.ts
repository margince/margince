// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { parseInline } from "./markdown-inline";

it("reads a destination with one balanced parenthesis pair and surrounding space", () => {
  expect(parseInline("[Docs]( \thttps://example.test/a(b) \t)")).toEqual([
    {
      kind: "link",
      href: "https://example.test/a(b)",
      children: [{ kind: "text", text: "Docs" }],
    },
  ]);
});

it("keeps an incomplete link with a long whitespace destination as text", () => {
  const source = `[Docs](${" ".repeat(50_000)}`;
  expect(parseInline(source)).toEqual([{ kind: "text", text: source }]);
});

it.each([
  "[Docs](https://example.test/a(b)",
  "[Docs](https://example.test/a(b(c)))",
  "[Docs](https://example.test/a b)",
])("keeps malformed destinations as text: %s", (source) => {
  expect(parseInline(source)).toEqual([{ kind: "text", text: source }]);
});

it.each([
  ["```a`b", [{ kind: "text", text: "```a`b" }]],
  [
    "``a`b`",
    [
      { kind: "text", text: "``a" },
      { kind: "code", text: "b" },
    ],
  ],
])("keeps a backtick run with no close as text, whole: %s", (source, nodes) => {
  expect(parseInline(source)).toEqual(nodes);
});

// Each opener once searched the rest of the line for its close.
it.each([
  ["one long run", `a${"`".repeat(100_000)}x`],
  [
    "runs of distinct lengths",
    Array.from({ length: 400 }, (_, k) => "`".repeat(k + 1)).join("x"),
  ],
])("reads %s with no close in linear time", (_, source) => {
  const started = performance.now();
  expect(parseInline(source)).toEqual([{ kind: "text", text: source }]);
  expect(performance.now() - started).toBeLessThan(500);
});
