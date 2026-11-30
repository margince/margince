// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { en as englishCopy } from "../i18n/en";
import {
  StandingTimeline,
  type TimelineEvent,
  type TimelineMark,
} from "./standingtimeline";
import type { TimelineHistory } from "./standingtimeline.zoombar";

afterEach(cleanup);

const events: TimelineEvent[] = [
  { key: "a", at: "2026-06-03", title: "Kickoff", kind: "done" },
  { key: "z", at: "2026-09-30", title: "Expected close", kind: "end" },
];

const mark = (
  over: Partial<TimelineMark> & Pick<TimelineMark, "key" | "at">,
): TimelineMark => ({
  precision: "instant",
  kind: "email",
  side: "theirs",
  what: "Email",
  title: "Scope question",
  detail: "From Dana Reyes",
  when: "10 Jul",
  ...over,
});

const draw = (
  marks: TimelineMark[],
  extra: Partial<TimelineEvent>[] = [],
  record = UTC_ZONE,
) =>
  render(
    <StandingTimeline
      label="Brandt over time"
      asOf="2026-08-13T09:00:00Z"
      record={record}
      events={[
        ...events,
        ...extra.map((e, i) => ({
          key: `x${i}`,
          at: "2026-07-01",
          title: "x",
          kind: "done" as const,
          ...e,
        })),
      ]}
      marks={marks}
    />,
  );

describe("an axis with nothing dated", () => {
  const drawOnly = (marks: TimelineMark[]) =>
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-08-13T09:00:00Z"
        record={UTC_ZONE}
        events={[]}
        marks={marks}
      />,
    );

  it("says nothing is dated when nothing is", () => {
    drawOnly([]);
    expect(
      screen.getByText(englishCopy["standing.timeline.empty"]),
    ).toBeInTheDocument();
  });

  it("draws a logged item rather than saying nothing is dated", () => {
    drawOnly([mark({ key: "m", at: "2026-08-10", when: "10 Aug" })]);
    expect(
      screen.queryByText(englishCopy["standing.timeline.empty"]),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: "Email, 10 Aug" }),
    ).toBeInTheDocument();
  });

  it("opens wide enough for a logged item older than a quarter", () => {
    drawOnly([mark({ key: "m", at: "2026-01-10", when: "10 Jan" })]);
    expect(
      screen.getByRole("button", { name: "Email, 10 Jan" }),
    ).toBeInTheDocument();
  });

  it("measures the canvas once a first logged item draws it", () => {
    const observed: Element[] = [];
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe(node: Element) {
          observed.push(node);
        }
        disconnect() {}
      },
    );
    try {
      const { rerender } = drawOnly([]);
      rerender(
        <StandingTimeline
          label="Brandt over time"
          asOf="2026-08-13T09:00:00Z"
          record={UTC_ZONE}
          events={[]}
          marks={[mark({ key: "m", at: "2026-08-10", when: "10 Aug" })]}
        />,
      );
      expect(
        observed.some((node) =>
          node.classList.contains("standing-timeline-canvas"),
        ),
      ).toBe(true);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe("marks on the line", () => {
  it("draws a chip for one logged item and opens a card of who, what and when", async () => {
    const user = userEvent.setup();
    draw([mark({ key: "m", at: "2026-07-10" })]);

    await user.click(screen.getByRole("button", { name: "Email, 10 Jul" }));

    const card = screen.getByRole("region", { name: "Email" });
    expect(card).toHaveTextContent("Scope question");
    expect(card).toHaveTextContent("From Dana Reyes · 10 Jul");
  });

  it("names a lone chip by its kind and its day, so it is not a second Email button", () => {
    draw([mark({ key: "m", at: "2026-07-10" })]);

    expect(screen.queryByRole("button", { name: "Email" })).toBeNull();
    expect(
      screen.getByRole("button", { name: "Email, 10 Jul" }),
    ).toBeInTheDocument();
  });

  it("draws one chip with a count for marks a day apart, naming the span", async () => {
    const user = userEvent.setup();
    draw([
      mark({ key: "m1", at: "2026-07-10", when: "10 Jul" }),
      mark({
        key: "m2",
        at: "2026-07-11",
        when: "11 Jul",
        title: "Re: scope",
        side: "ours",
      }),
    ]);

    await user.click(
      screen.getByRole("button", { name: "2 entries, 10 Jul to 11 Jul" }),
    );

    expect(screen.getByRole("region")).toHaveTextContent("Re: scope");
    expect(screen.getByRole("region")).toHaveTextContent("Scope question");
  });

  it("leaves out a mark an event already stands for", () => {
    draw(
      [mark({ key: "m", at: "2026-07-10" })],
      [{ at: "2026-07-10", activityIds: ["m"] }],
    );

    expect(screen.queryByRole("button", { name: "Email, 10 Jul" })).toBeNull();
  });

  it("keeps the mark of an event folded into a neighbour's label, which names it nowhere", () => {
    draw(
      [mark({ key: "m", at: "2026-07-10" })],
      [
        { at: "2026-07-10", activityIds: ["m"] },
        { at: "2026-07-10T12:00:00Z", title: "Call", kind: "last" },
      ],
    );

    expect(
      screen.getByRole("button", { name: "Email, 10 Jul" }),
    ).toBeInTheDocument();
  });

  it("leaves a mark older than the zoom off the line until the reader zooms out", async () => {
    const user = userEvent.setup();
    draw([mark({ key: "old", at: "2025-01-10" })]);
    expect(screen.queryByRole("button", { name: "Email, 10 Jul" })).toBeNull();

    await user.click(screen.getByRole("button", { name: "All time" }));

    expect(
      screen.getByRole("button", { name: "Email, 10 Jul" }),
    ).toBeInTheDocument();
  });

  // Read at 23:00 on 13 Aug in Kiritimati: a day entry for the 13th is stored
  // at noon UTC, later than that instant, and has still happened.
  it("draws a day entry dated today, which the owner admits as begun", () => {
    const today = "2026-08-13T12:00:00Z";
    draw(
      [mark({ key: "day", at: today, precision: "day" })],
      [],
      "Pacific/Kiritimati",
    );
    expect(
      screen.getByRole("button", { name: "Email, 10 Jul" }),
    ).toBeInTheDocument();
    cleanup();
    draw([mark({ key: "later", at: today })], [], "Pacific/Kiritimati");
    expect(screen.queryByRole("button", { name: "Email, 10 Jul" })).toBeNull();
  });

  it("keeps the chips out of the hidden canvas, where a control would be unreachable", () => {
    draw([mark({ key: "m", at: "2026-07-10" })]);

    expect(
      screen
        .getByRole("button", { name: "Email, 10 Jul" })
        .closest("[aria-hidden='true']"),
    ).toBeNull();
  });

  it("says how many more a long cluster holds and leaves them to History", async () => {
    const user = userEvent.setup();
    draw(
      Array.from({ length: 8 }, (_, index) =>
        mark({
          key: `m${index}`,
          at: "2026-07-10",
          title: `Note ${index}`,
          kind: "note",
          side: undefined,
        }),
      ),
    );

    await user.click(screen.getByRole("button", { name: /8 entries/ }));

    expect(screen.getByRole("region")).toHaveTextContent("2 more in History");
  });
});

describe("a deal's outcome", () => {
  it("stands as a flag in its tone where the deal was decided, not as a dot", () => {
    const { container } = render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-08-13T09:00:00Z"
        record={UTC_ZONE}
        events={[
          { key: "a", at: "2026-06-03", title: "Kickoff", kind: "done" },
          {
            key: "c",
            at: "2026-07-20T10:00:00Z",
            title: "Lost",
            kind: "end",
            outcome: "lost",
          },
        ]}
      />,
    );

    const flags = container.querySelectorAll(".standing-timeline-flag");
    expect(flags).toHaveLength(1);
    expect(flags[0]).toHaveAttribute("data-outcome", "lost");
    expect(container.querySelectorAll(".standing-timeline-dot")).toHaveLength(
      1,
    );
  });

  it("stands as a flag for a won deal too", () => {
    const { container } = render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-08-13T09:00:00Z"
        record={UTC_ZONE}
        events={[
          { key: "a", at: "2026-06-03", title: "Kickoff", kind: "done" },
          {
            key: "c",
            at: "2026-08-05T15:00:00Z",
            title: "Won",
            kind: "end",
            outcome: "won",
          },
        ]}
      />,
    );

    expect(container.querySelector(".standing-timeline-flag")).toHaveAttribute(
      "data-outcome",
      "won",
    );
  });
});

describe("a date far ahead", () => {
  it("is drawn past a break that names its month and year", () => {
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-08-13T09:00:00Z"
        record={UTC_ZONE}
        events={[
          { key: "a", at: "2026-07-20", title: "Kickoff", kind: "done" },
          { key: "z", at: "2029-08-29", title: "Expected close", kind: "end" },
        ]}
      />,
    );

    expect(screen.getByText("August 2029")).toBeInTheDocument();
    expect(screen.queryByText("2028")).toBeNull();
  });
});

describe("an axis over several years", () => {
  it("names the years on its grid lines, not the months", () => {
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-11-16T09:00:00Z"
        record={UTC_ZONE}
        events={[
          { key: "a", at: "2020-11-15", title: "Target end", kind: "end" },
          { key: "z", at: "2026-11-16", title: "Opened", kind: "done" },
        ]}
      />,
    );

    expect(screen.getByText("2021")).toBeInTheDocument();
    expect(screen.queryByText("January")).toBeNull();
  });

  it("names the year on the first month line and on each that opens a year", () => {
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2027-02-10T09:00:00Z"
        record={UTC_ZONE}
        events={[
          { key: "a", at: "2026-10-03", title: "Kickoff", kind: "done" },
          { key: "z", at: "2027-02-10", title: "Review", kind: "last" },
        ]}
      />,
    );

    expect(screen.getByText("February 2026")).toBeInTheDocument();
    expect(screen.getByText("February 2027")).toBeInTheDocument();
    expect(screen.getByText("October")).toBeInTheDocument();
  });
});

describe("an axis across New Year", () => {
  const labels = () =>
    [...document.querySelectorAll(".standing-timeline-tick-label")].map(
      (label) => label.textContent,
    );

  it("keeps the label that opens the new year on a narrow canvas", () => {
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(
          private readonly measured: (
            entries: { contentRect: { width: number } }[],
          ) => void,
        ) {}
        observe() {
          this.measured([{ contentRect: { width: 300 } }]);
        }
        disconnect() {}
      },
    );
    try {
      render(
        <StandingTimeline
          label="Brandt over time"
          asOf="2027-01-10T09:00:00Z"
          record={UTC_ZONE}
          events={[
            { key: "a", at: "2026-02-01", title: "Kickoff", kind: "done" },
            { key: "z", at: "2027-12-01", title: "Go-live", kind: "end" },
          ]}
        />,
      );
      expect(labels()[0]).toBe("January 2026");
      expect(labels()).toContain("January 2027");
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("names the year on the week line that opens it", async () => {
    const user = userEvent.setup();
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2027-01-03T09:00:00Z"
        record={UTC_ZONE}
        events={[
          { key: "a", at: "2026-12-20", title: "Kickoff", kind: "done" },
          { key: "z", at: "2027-01-03", title: "Review", kind: "last" },
        ]}
      />,
    );
    await user.click(screen.getByRole("button", { name: "Month" }));
    expect(labels()).toContain("5 Jan 2027");
    expect(labels()).toContain("8 Dec");
  });
});

describe("the zoom", () => {
  // A row the record's list loaded, mark or not; only its date is read.
  const row = (at: string) => ({ occurred_at: `${at}T09:00:00Z` });
  const older = (over: Partial<TimelineHistory>): TimelineHistory => ({
    activities: [row("2026-08-01")],
    hasNextPage: true,
    isFetchingNextPage: false,
    isError: false,
    fetchNextPage: () => undefined,
    ...over,
  });
  // An event's label on the canvas, not its line in the screen reader's list.
  const TITLE = ".standing-timeline-title";
  const sameMonth: TimelineEvent[] = [
    { key: "a", at: "2026-08-03", title: "Kickoff", kind: "done" },
    { key: "b", at: "2026-08-10", title: "Last call", kind: "last" },
  ];
  const zoomed = (over: Partial<Parameters<typeof StandingTimeline>[0]> = {}) =>
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-08-13T09:00:00Z"
        record={UTC_ZONE}
        events={sameMonth}
        {...over}
      />,
    );

  it("opens at a quarter, so a busy month never hides the two before it", () => {
    zoomed({ marks: [mark({ key: "june", at: "2026-06-02" })] });

    expect(screen.getByRole("button", { name: "Quarter" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(
      screen.getByRole("button", { name: "Email, 10 Jul" }),
    ).toBeInTheDocument();
  });

  it("opens wide enough for every event it names", () => {
    zoomed({
      events: [
        { key: "a", at: "2025-06-01", title: "Kickoff", kind: "done" },
        ...sameMonth,
      ],
    });

    expect(screen.getByRole("button", { name: "All time" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(screen.getByText("Kickoff", { selector: TITLE })).toBeVisible();
  });

  it("on Month draws only the last month and leaves older events off", async () => {
    const user = userEvent.setup();
    zoomed({
      events: [
        { key: "a", at: "2026-05-04", title: "Kickoff", kind: "done" },
        { key: "b", at: "2026-08-10", title: "Last call", kind: "last" },
      ],
    });
    expect(screen.getByText("Kickoff", { selector: TITLE })).toBeVisible();

    await user.click(screen.getByRole("button", { name: "Month" }));

    expect(screen.queryByText("Kickoff", { selector: TITLE })).toBeNull();
    expect(screen.getByText("Last call", { selector: TITLE })).toBeVisible();
  });

  it("pages older rows in while the zoom reaches past the oldest one on hand", () => {
    const fetchNextPage = vi.fn();
    zoomed({
      marks: [mark({ key: "m", at: "2026-08-01" })],
      history: older({ fetchNextPage }),
    });

    expect(fetchNextPage).toHaveBeenCalledTimes(1);
    expect(
      screen.getByText(englishCopy["standing.timeline.loadingOlder"]),
    ).toBeInTheDocument();
  });

  it("asks for nothing once the rows on hand reach the zoom's start", () => {
    const fetchNextPage = vi.fn();
    zoomed({
      history: older({ fetchNextPage, activities: [row("2026-04-01")] }),
    });

    expect(fetchNextPage).not.toHaveBeenCalled();
    expect(
      screen.queryByText(englishCopy["standing.timeline.loadingOlder"]),
    ).toBeNull();
  });

  it("reads a task's date as well, though a task draws no mark", () => {
    const fetchNextPage = vi.fn();
    zoomed({
      marks: [mark({ key: "m", at: "2026-08-01" })],
      history: older({ fetchNextPage, activities: [row("2026-04-01")] }),
    });

    expect(fetchNextPage).not.toHaveBeenCalled();
  });

  it("stops asking once a page fails, so a refusal is not asked again", () => {
    const fetchNextPage = vi.fn();
    zoomed({
      marks: [mark({ key: "m", at: "2026-08-01" })],
      history: older({ fetchNextPage, isError: true }),
    });

    expect(fetchNextPage).not.toHaveBeenCalled();
    expect(
      screen.getByText(englishCopy["standing.timeline.olderFailed"]),
    ).toBeInTheDocument();
  });

  it("stops at 200 rows, tasks included, and leaves the rest to History", () => {
    const fetchNextPage = vi.fn();
    const tasks = Array.from({ length: 200 }, () => row("2026-08-01"));
    zoomed({
      marks: [mark({ key: "m", at: "2026-08-01" })],
      history: older({ fetchNextPage, activities: tasks }),
    });

    expect(fetchNextPage).not.toHaveBeenCalled();
    expect(
      screen.getByText(englishCopy["standing.timeline.olderOnHistory"]),
    ).toBeInTheDocument();
  });

  it("asks for no second page while one is on its way", () => {
    const fetchNextPage = vi.fn();
    zoomed({
      marks: [mark({ key: "m", at: "2026-08-01" })],
      history: older({ fetchNextPage, isFetchingNextPage: true }),
    });

    expect(fetchNextPage).not.toHaveBeenCalled();
  });
});

describe("the events on the line", () => {
  it("lists each event as one item, and the gap as none", () => {
    render(
      <StandingTimeline
        label="Brandt over time"
        asOf="2026-08-13T09:00:00Z"
        record={UTC_ZONE}
        events={[
          ...events,
          { key: "w", at: "2026-08-20", title: "Walkthrough", kind: "ahead" },
        ]}
        gap={{ from: "2026-08-01", title: "12 days", sub: "no reply" }}
      />,
    );

    const list = screen.getByRole("list", { name: "Brandt over time" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(3);
  });
});
