// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The three views carry their counts. A view draws a number only as far as
// the server counted it. An exact count shows plain and a partial one as a floor.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithQueryClient } from "../../testing/queryrender";
import { day } from "../../testing/worklist.testkit";
import type { Worklist } from "./worklist.queries";
import { viewHeadline, WorklistViewPicker } from "./worklist.views";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Count = Worklist["counts"][number];

const exact = (category: Count["category"], considered: number): Count => ({
  category,
  considered,
  shown: considered,
  more_available: false,
});

const counted = [
  exact("tasks", 9),
  exact("customer_waiting", 3),
  exact("decisions", 4),
  exact("system", 2),
];

const TOTAL = { urgent: 1, due: 2, in_play: 0, lower_priority: 1, total: 12 };

// The name a screen reader announces, such as "Today, 12". The test DOM puts a
// space before the comma the browser joins to the label.
const named = (expected: string) => (name: string) =>
  name
    .split(",")
    .map((part) => part.trimEnd())
    .join(",") === expected;

function picker(counts: Count[], view: "today" | "decisions") {
  renderWithQueryClient(
    <WorklistViewPicker
      day={day({ counts, summary: TOTAL })}
      view={view}
      onView={() => {}}
    />,
  );
  return within(screen.getByRole("group", { name: "Work view" }));
}

it("draws a count that is only a floor with a plus", () => {
  const views = picker(
    [
      ...counted.filter((count) => count.category !== "decisions"),
      {
        category: "decisions",
        considered: 200,
        shown: 25,
        more_available: true,
      },
    ],
    "decisions",
  );
  expect(
    views.getByRole("button", { name: named("Decisions, 200+") }),
  ).toBeVisible();
  expect(views.getByRole("button", { name: named("Today, 12") })).toBeVisible();
});

it("draws every count that is exact as a plain number", () => {
  const views = picker(counted, "today");
  for (const name of ["Today, 12", "Decisions, 4", "System, 2"]) {
    expect(views.getByRole("button", { name: named(name) })).toBeVisible();
  }
});

it("reads a floor the same as the view's headline once more rows load", () => {
  const counts: Count[] = [
    { category: "decisions", considered: 2, shown: 2, more_available: true },
  ];
  const loaded = [1, 2, 3].map((n) => ({
    id: `decision-${n}`,
    occurred_precision: "instant" as const,
    source: "task" as const,
    category: "decisions" as const,
    level: 4,
    consequence: "task_slips" as const,
    title: `Decide ${n}`,
    because: [],
    actions: [],
  }));
  const page = day({ counts, summary: TOTAL });
  renderWithQueryClient(
    <WorklistViewPicker
      day={page}
      loaded={loaded}
      view="decisions"
      onView={() => {}}
    />,
  );
  const views = within(screen.getByRole("group", { name: "Work view" }));
  expect(
    views.getByRole("button", { name: named("Decisions, 3+") }),
  ).toBeVisible();
  expect(viewHeadline(page, "decisions", "en", loaded)).toContain("3+");
});
