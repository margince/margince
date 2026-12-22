// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The panels a view draws its rows in, and which of them says "AI".

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithQueryClient } from "../../testing/queryrender";
import { day, row, stub } from "../../testing/worklist.testkit";
import { TodayPanel, ViewPanel } from "./worklist.queue";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("names the panel of the Decisions view by the view", () => {
  stub(day());
  renderWithQueryClient(
    <ViewPanel
      view="decisions"
      items={[
        row({
          source: "dedupe_candidate",
          category: "decisions",
          destination: "review",
        }),
      ]}
      rows={{
        positions: new Map(),
        owner: "",
        selectedId: "",
        onSelect: vi.fn(),
        onOpenEmail: vi.fn(),
        onView: vi.fn(),
        picks: { offered: false, picked: new Set<string>(), toggle: vi.fn() },
      }}
    />,
  );
  expect(screen.getByText("Decisions")).toBeVisible();
});

it.each([
  ["mine", "", true],
  ["mine", "colleague", false],
  ["team", "", false],
  ["unassigned", "", false],
  ["all", "", false],
] as const)(
  "says AI only over the reader's own day (scope %s, owner %j)",
  (scope, owner, ai) => {
    stub(day());
    const { container } = renderWithQueryClient(
      <TodayPanel
        day={{ ...day(), scope }}
        items={[]}
        hasMore={false}
        select={null}
        rows={{
          positions: new Map(),
          owner,
          selectedId: "",
          onSelect: vi.fn(),
          onOpenEmail: vi.fn(),
          onView: vi.fn(),
          picks: { offered: false, picked: new Set<string>(), toggle: vi.fn() },
        }}
      />,
    );
    expect(container.querySelector(".panel-ai") !== null).toBe(ai);
    expect(container.querySelector(".badge-ai") !== null).toBe(ai);
  },
);
