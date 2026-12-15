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
  type RecordLineProps,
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

const line = (over: Partial<RecordLineProps> = {}) => ({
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
});
