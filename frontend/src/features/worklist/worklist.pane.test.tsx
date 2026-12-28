// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { day, renderWorklist, row, stub } from "../../testing/worklist.testkit";

// The full list opens a row in a drawer or on its record's page, so nothing
// stands beside it.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it.each([
  ["contact", "Kirsten Vogel"],
  ["deal", "Northstar"],
] as const)("draws no pane beside a row about a %s", async (type, label) => {
  stub(
    day({
      queue: [
        row({
          subject: { type, id: "01a05500-0000-7000-8000-0000000000aa", label },
        }),
      ],
    }),
  );
  renderWorklist();

  await screen.findByText(label);
  expect(screen.queryByRole("complementary")).toBeNull();
});
