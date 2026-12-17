// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { en as englishCopy } from "../i18n/en";
import {
  StandingTimeline,
  StandingTimelinePanel,
  type TimelineEvent,
  type TimelineMark,
} from "./standingtimeline";

afterEach(cleanup);

const AS_OF = "2026-12-09T09:00:00Z";

const kickoff: TimelineEvent = {
  key: "a",
  at: "2026-06-03",
  precision: "day",
  title: "Kickoff",
  kind: "done",
};

const mark = (
  over: Partial<TimelineMark> & Pick<TimelineMark, "key" | "at">,
): TimelineMark => ({
  precision: "instant",
  kind: "email",
  side: "theirs",
  what: "Email",
  title: "Scope question",
  detail: "From Dana Reyes",
  when: "25 Nov",
  ...over,
});

const line = (over: Partial<Parameters<typeof StandingTimeline>[0]> = {}) => ({
  label: "Katrin over time",
  asOf: AS_OF,
  record: UTC_ZONE,
  events: [kickoff],
  marks: [mark({ key: "1", at: "2026-11-25T10:00:00Z" })],
  ...over,
});

describe("the line while its rows are read", () => {
  it("says it is busy and draws no chip yet", () => {
    render(
      <StandingTimeline
        {...line({
          history: {
            activities: [],
            hasNextPage: false,
            isFetchingNextPage: false,
            fetchNextPage: () => undefined,
            isError: false,
            isPending: true,
          },
        })}
      />,
    );
    expect(
      screen.getByRole("group", { name: "Katrin over time" }),
    ).toHaveAttribute("aria-busy", "true");
    expect(document.querySelector(".standing-timeline-mark")).toBeNull();
  });
});

describe("the line as the head of History", () => {
  it("is one titled pane holding the line", () => {
    render(<StandingTimelinePanel {...line()} />);
    expect(
      screen.getByText(englishCopy["standing.timeline.title"]),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("group", { name: "Katrin over time" }),
    ).toBeInTheDocument();
  });

  it("draws no pane for a record with nothing dated", () => {
    const { container } = render(
      <StandingTimelinePanel {...line({ events: [], marks: [] })} />,
    );
    expect(container).toBeEmptyDOMElement();
  });
});

describe("the key", () => {
  it("names one lane for each side the record has a mark on", () => {
    render(
      <StandingTimeline
        {...line({
          marks: [
            mark({ key: "1", at: "2026-10-10T09:00:00Z" }),
            mark({ key: "2", at: "2026-10-18T09:00:00Z", side: "ours" }),
            mark({
              key: "3",
              at: "2026-11-02T09:00:00Z",
              kind: "meeting",
              side: undefined,
            }),
          ],
        })}
      />,
    );
    expect(
      document.querySelectorAll(".standing-timeline-key-item"),
    ).toHaveLength(3);
  });

  it("takes the caller's name for the axis and adds one entry per tone", () => {
    const meeting = (key: string, at: string) =>
      mark({ key, at, kind: "meeting", side: undefined, what: "Meeting" });
    render(
      <StandingTimeline
        {...line({
          axisName: "Meetings",
          marks: [
            meeting("1", "2026-10-02T09:00:00Z"),
            {
              ...meeting("2", "2026-10-20T09:00:00Z"),
              state: { word: "No-show", tone: "warning" },
            },
            {
              ...meeting("3", "2026-11-12T09:00:00Z"),
              state: { word: "No-show", tone: "warning" },
            },
          ],
        })}
      />,
    );
    const items = [
      ...document.querySelectorAll(".standing-timeline-key-item"),
    ].map((item) => [item.textContent, item.getAttribute("data-tone")]);
    expect(items).toEqual([
      ["Meetings", null],
      ["No-show", "warning"],
    ]);
  });
});

describe("a mark's state", () => {
  const meeting = (key: string, at: string, state?: TimelineMark["state"]) =>
    mark({
      key,
      at,
      kind: "meeting",
      side: undefined,
      what: "Meeting",
      when: at.slice(5, 10),
      state,
    });

  it("tones a lone chip and names its state with it", () => {
    render(
      <StandingTimeline
        {...line({
          marks: [
            meeting("1", "2026-10-02T09:00:00Z", {
              word: "Canceled",
              tone: "muted",
            }),
          ],
        })}
      />,
    );
    expect(
      screen.getByRole("button", { name: "Meeting, 10-02, Canceled" }),
    ).toHaveAttribute("data-tone", "muted");
  });

  it("gives a shared chip whose marks differ the edge of the telling one, and names it", () => {
    render(
      <StandingTimeline
        {...line({
          marks: [
            meeting("1", "2026-11-30T09:00:00Z"),
            meeting("2", "2026-11-30T10:00:00Z", {
              word: "No-show",
              tone: "warning",
            }),
          ],
        })}
      />,
    );
    const chip = document.querySelector(".standing-timeline-mark");
    expect(chip).toHaveTextContent("2");
    expect(chip).not.toHaveAttribute("data-tone");
    expect(chip).toHaveAttribute("data-tone-part", "warning");
    expect(chip?.getAttribute("aria-label")).toMatch(/, No-show$/);
  });
});

describe("a silence", () => {
  const gap = (from: string) => ({
    from,
    title: "14 days",
    sub: "since last contact",
    tone: "danger" as const,
  });

  it("draws a hairline where it began and names it as a stop", () => {
    render(
      <StandingTimeline
        {...line({ events: [], gap: gap("2026-11-25T10:00:00Z") })}
      />,
    );
    expect(document.querySelector(".standing-timeline-gap")).not.toBeNull();
    expect(
      document.querySelector('.standing-timeline-stop-tick[data-tone="gap"]'),
    ).not.toBeNull();
  });

  it("names a silence older than the zoom with no hairline of its own", async () => {
    render(
      <StandingTimeline
        {...line({
          events: [],
          marks: [mark({ key: "1", at: "2026-09-05T10:00:00Z" })],
          gap: gap("2026-09-05T10:00:00Z"),
        })}
      />,
    );
    const stage = screen.getByRole("group", { name: "Katrin over time" });
    await userEvent.click(within(stage).getByRole("button", { name: "Month" }));
    expect(document.querySelector(".standing-timeline-gap")).toBeNull();
    expect(
      document.querySelector('.standing-timeline-stop-label[data-tone="gap"]'),
    ).not.toBeNull();
  });

  it("draws one that ended between its two days", () => {
    render(
      <StandingTimeline
        {...line({
          events: [],
          marks: [
            mark({ key: "1", at: "2026-09-01T10:00:00Z" }),
            mark({ key: "2", at: "2026-11-20T10:00:00Z" }),
          ],
          gap: { ...gap("2026-09-01T10:00:00Z"), to: "2026-11-20T10:00:00Z" },
        })}
      />,
    );
    expect(document.querySelector(".standing-timeline-gap")).not.toBeNull();
    expect(screen.getByText("14 days")).toBeInTheDocument();
  });

  it("draws nothing of one that ended before the zoom", async () => {
    render(
      <StandingTimeline
        {...line({
          events: [],
          marks: [mark({ key: "1", at: "2026-08-01T10:00:00Z" })],
          gap: { ...gap("2026-08-01T10:00:00Z"), to: "2026-09-01T10:00:00Z" },
        })}
      />,
    );
    const stage = screen.getByRole("group", { name: "Katrin over time" });
    await userEvent.click(within(stage).getByRole("button", { name: "Month" }));
    expect(document.querySelector(".standing-timeline-gap")).toBeNull();
    expect(screen.queryByText("14 days")).toBeNull();
  });
});
