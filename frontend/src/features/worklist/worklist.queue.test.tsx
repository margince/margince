// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import { day, renderWorklist, row, stub } from "../../testing/worklist.testkit";
import { NO_PICKS } from "./worklist.bulkdone";
import type { WorklistItem } from "./worklist.queries";
import { TodayRows, WorklistRows } from "./worklist.queue";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const rows = {
  owner: "",
  onOpenEmail: vi.fn(),
  onView: vi.fn(),
  picks: NO_PICKS,
};

const mail = (id: string, over: Partial<WorklistItem> = {}) =>
  row({
    id,
    source: "awaiting_reply",
    title: "Pricing",
    contact: { id, label: `Mail ${id}` },
    band: "now",
    ...over,
  });

// Each group as its heading, its figure and the rows under it.
function groups() {
  return screen.getAllByRole("region").map((group) => [
    within(group).getByRole("heading").textContent,
    group.querySelector(".work-group-figure")?.textContent,
    within(group)
      .getAllByRole("listitem")
      .map((line) => line.querySelector(".work-row-title")?.textContent),
  ]);
}

function drawToday(items: readonly WorklistItem[], hasMore = false) {
  stub(day());
  renderWithQueryClient(
    <TodayRows items={items} hasMore={hasMore} rows={rows} />,
  );
}

it("groups the mails that wait for an answer after Now", () => {
  drawToday([
    row({ id: "a", title: "First", band: "now" }),
    mail("m"),
    row({ id: "b", title: "Second", band: "now" }),
    mail("n", { band: "keep_momentum" }),
    row({ id: "c", title: "Third", band: "keep_momentum" }),
  ]);
  expect(groups()).toEqual([
    ["Now", "2", ["First", "Second"]],
    [en["workKind.follow"], "2", ["Mail m", "Mail n"]],
    [en["worklist.band.keep_momentum"], "1", ["Third"]],
  ]);
});

it("keeps a pinned mail where the reader put it", () => {
  drawToday([
    mail("m", { because: [{ kind: "pinned" }] }),
    row({ id: "a", title: "First", band: "now" }),
  ]);
  expect(groups()).toEqual([["Now", "2", ["Mail m", "First"]]]);
});

it("marks a count more rows may join as a floor", () => {
  drawToday(
    [
      row({ id: "a", title: "First", band: "now" }),
      mail("m"),
      row({ id: "c", title: "Third", band: "keep_momentum" }),
    ],
    true,
  );
  expect(groups().map(([, figure]) => figure)).toEqual(["1", "1+", "1+"]);
});

it("folds nothing, so Select all takes no row out of sight", () => {
  drawToday(
    Array.from({ length: 12 }, (_, at) =>
      row({ id: `r${at}`, title: `Row ${at}`, band: "now" }),
    ),
  );
  expect(screen.getAllByRole("listitem")).toHaveLength(12);
});

it("draws a view the tab names without a heading of its own", () => {
  stub(day());
  renderWithQueryClient(
    <WorklistRows
      items={[row({ source: "approval", category: "decisions" })]}
      {...rows}
    />,
  );
  expect(screen.queryByRole("heading")).toBeNull();
  expect(screen.getAllByRole("listitem")).toHaveLength(1);
});

it.each([
  [true, true],
  [false, false],
  [undefined, false],
])(
  "says AI only where the review took part in the order (%s)",
  async (ordered_by_review, ai) => {
    stub(day({ ordered_by_review, queue: [row({ title: "First" })] }));
    const { container } = renderWorklist();
    await screen.findByText("First");
    expect(container.querySelector(".badge-ai") !== null).toBe(ai);
  },
);
