// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the Worklist body says around its rows. A view ends with a line, a
// batch still loading or failed shows its own state, and sections are optional.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import { day, row, stub } from "../../testing/worklist.testkit";
import { WorklistBody } from "./worklist.body";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Props = ComponentProps<typeof WorklistBody>;

function renderBody(over: Partial<Props> = {}) {
  stub(day());
  return renderWithQueryClient(
    <WorklistBody
      day={day()}
      queue={[]}
      scope="mine"
      view="today"
      filter="all"
      owner=""
      selectedId="none"
      onScope={vi.fn()}
      onView={vi.fn()}
      onFilter={vi.fn()}
      onOwner={vi.fn()}
      onSelect={vi.fn()}
      onOpenEmail={vi.fn()}
      onRefresh={vi.fn()}
      onMore={vi.fn()}
      cursor={undefined}
      complete={false}
      loadingMore={false}
      moreFailed={false}
      walk={undefined}
      {...over}
    />,
  );
}

const decision = row({
  source: "dedupe_candidate",
  category: "decisions",
  destination: "review",
});
const decisionsDay = day({
  counts: [
    { category: "decisions", considered: 1, shown: 1, more_available: false },
  ],
  summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
});

describe("where a Decisions view ends", () => {
  it("says every decision is loaded once the last batch is in", () => {
    renderBody({
      view: "decisions",
      queue: [decision],
      day: decisionsDay,
      complete: true,
    });
    expect(screen.getByText(en["worklist.end.decisions"])).toBeVisible();
  });

  it("says nothing of an end while more batches remain", () => {
    renderBody({
      view: "decisions",
      queue: [decision],
      day: decisionsDay,
      complete: false,
    });
    expect(screen.getAllByRole("listitem").length).toBeGreaterThan(0);
    expect(screen.queryByText(en["worklist.end.decisions"])).toBeNull();
  });
});

describe("a batch that has no rows yet", () => {
  it("says more loads as the reader scrolls while the next batch is on its way", () => {
    renderBody({ cursor: "page-2", loadingMore: true });
    expect(screen.getByText(en["worklist.emptyPage"])).toBeVisible();
    expect(screen.getByText(en["scrollSentinel.loading"])).toBeVisible();
  });

  it("offers a retry when the next batch failed", () => {
    renderBody({
      view: "decisions",
      queue: [decision],
      day: decisionsDay,
      cursor: "page-2",
      complete: false,
      moreFailed: true,
    });
    expect(screen.getByText(en["scrollSentinel.failed"])).toBeVisible();
    expect(screen.getByRole("button", { name: "Retry" })).toBeVisible();
  });
});

describe("the sections a quiet day still names", () => {
  it("names the optional reconnections, each with its reason, and that more exist", () => {
    renderBody({
      day: day({
        optional_relationships: [
          row({
            id: "01930000-0000-7000-8000-000000000031",
            source: "relationship_decay",
            category: "relationships",
            level: 6,
            title: "Demo contact",
            because: [
              { kind: "quiet_days", value: { kind: "days", days: 180 } },
            ],
            actions: ["open", "dismiss"],
            move: { action: "draft_email" },
          }),
        ],
        optional_relationships_more_available: true,
      }),
    });
    expect(
      screen.getByText(en["worklist.relationships.optional"]),
    ).toBeVisible();
    expect(
      screen.getByText("No recent contact with Demo contact"),
    ).toBeVisible();
    expect(screen.getByText(en["worklist.relationships.more"])).toBeVisible();
  });

  it("says the System view has no notice or problem to fix", () => {
    renderBody({ view: "system" });
    expect(screen.getByText(en["worklist.clear.system"])).toBeVisible();
  });

  it("names the upcoming and backlog fold when only upcoming items wait", () => {
    renderBody({
      queue: [row({ title: "Send the pricing sheet" })],
      day: day({
        counts: [
          { category: "tasks", considered: 1, shown: 1, more_available: false },
          {
            category: "upcoming",
            considered: 4,
            shown: 0,
            more_available: false,
          },
        ],
        summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
      }),
    });
    expect(screen.getByText(en["worklist.filter.upcoming"])).toBeVisible();
  });
});
