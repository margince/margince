// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The Decisions and System views draw their rows in one panel named by the view.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithQueryClient } from "../../testing/queryrender";
import { day, row, stub } from "../../testing/worklist.testkit";
import { ViewPanel } from "./worklist.queue";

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
