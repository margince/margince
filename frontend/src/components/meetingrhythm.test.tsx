// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { ViewerZoneProvider } from "../lib/viewerzone";
import { meeting } from "../testing/meetingfixture";
import {
  longestSilence,
  MeetingRhythm,
  type MeetingRhythmLabels,
  rhythmCounts,
  rhythmMeetings,
  showsMeetingRhythm,
} from "./meetingrhythm";

afterEach(cleanup);

const AS_OF = "2026-12-17T14:00:00Z";
const READ = { asOf: AS_OF, record: UTC_ZONE };

const labels: MeetingRhythmLabels = {
  title: "Meeting rhythm",
  label: "Meetings with Alice",
  meetings: "Meetings",
  meeting: "Meeting",
  noShow: "No-show",
  canceled: "Canceled",
  awaiting: "Outcome missing",
  held: (count, more) => `${count}${more ? "+" : ""} held in the past year`,
  noShows: (count, more) =>
    `${count}${more ? "+" : ""} ${count === 1 ? "no-show" : "no-shows"}`,
  booked: "Booked",
  silence: (days) => `${days} days quiet`,
};

const held = (id: string, at: string, subject = "Weekly call") =>
  meeting(id, at, subject, "held");

const year = [
  held("m1", "2026-03-02T09:00:00Z"),
  held("m2", "2026-04-01T09:00:00Z"),
  meeting("m3", "2026-05-04T09:00:00Z", "Pricing", "no_show"),
  held("m4", "2026-08-03T09:00:00Z"),
  meeting("m5", "2026-09-07T09:00:00Z", "Steering", "canceled"),
  held("m6", "2026-11-02T09:00:00Z"),
  meeting("m7", "2026-12-21T10:00:00Z", "Retrofit scope", "booked"),
];

function draw(over: Partial<Parameters<typeof MeetingRhythm>[0]> = {}) {
  return render(
    <LocaleProvider initial="en">
      <ViewerZoneProvider zone={UTC_ZONE}>
        <MeetingRhythm meetings={year} asOf={AS_OF} labels={labels} {...over} />
      </ViewerZoneProvider>
    </LocaleProvider>,
  );
}

describe("whether the spine shows", () => {
  it("needs three meetings, past or booked ahead", () => {
    expect(showsMeetingRhythm(year.slice(0, 2), READ)).toBe(false);
    expect(showsMeetingRhythm(year.slice(0, 3), READ)).toBe(true);
  });

  it("counts the next meeting once, whether or not the page holds it", () => {
    const two = year.slice(0, 2);
    const booked = meeting("m7", "2026-12-21T10:00:00Z", "Retrofit", "booked");
    const next = {
      activity_id: "m7",
      starts_at: "2026-12-21T10:00:00Z",
      occurred_precision: "instant" as const,
    };
    expect(showsMeetingRhythm(two, { ...READ, next })).toBe(true);
    expect(rhythmMeetings([...two, booked], { ...READ, next }).ahead).toEqual([
      expect.objectContaining({ key: "ahead-m7", kind: "ahead" }),
    ]);
  });

  it("leaves out rows the reader may not open, archived, moved or another's transcript", () => {
    const rows = [
      held("a", "2026-10-01T09:00:00Z"),
      meeting("b", "2026-10-08T09:00:00Z", "Hidden", "held", {
        content_state: "withheld",
      }),
      meeting("c", "2026-10-15T09:00:00Z", "Moved", "rescheduled"),
      meeting("d", "2026-10-22T09:00:00Z", "Gone", "held", {
        archived_at: "2026-10-23T09:00:00Z",
      }),
      meeting("e", "2026-10-01T09:30:00Z", "Transcript", "held", {
        meeting_status: null,
        source_system: "transcript",
        source_activity_id: "a",
      }),
    ];
    expect(showsMeetingRhythm(rows, READ)).toBe(false);
    expect(showsMeetingRhythm([...rows, ...year.slice(0, 2)], READ)).toBe(true);
  });
});

describe("the two counts", () => {
  it("counts held and no-shows in the twelve months before the read, never a meeting the team called off", () => {
    const old = held("old", "2025-11-30T09:00:00Z");
    const awaiting = meeting("w", "2026-12-01T09:00:00Z", "Lunch", "booked");
    const { past } = rhythmMeetings([...year, old, awaiting], READ);
    expect(rhythmCounts(past, READ)).toMatchObject({ held: 4, noShows: 1 });
  });
});

describe("a list not read back a year", () => {
  const partial = { ...READ, readBackTo: Date.parse("2026-06-01T00:00:00Z") };

  it("marks both counts as partial until the list is read back past the year", () => {
    const { past } = rhythmMeetings(year, READ);
    expect(rhythmCounts(past, READ).partial).toBe(false);
    expect(rhythmCounts(past, partial).partial).toBe(true);
    expect(
      rhythmCounts(past, { ...READ, readBackTo: Date.parse("2025-12-01Z") })
        .partial,
    ).toBe(false);
  });

  it("heads the pane with counts that pages unread may still raise", () => {
    draw({ readBackTo: partial.readBackTo });
    expect(
      screen.getByText("4+ held in the past year · 1+ no-show"),
    ).toBeInTheDocument();
  });

  it("says nothing of a year it has not read when no meeting held was read", () => {
    const booked = ["2026-12-21", "2026-12-22", "2026-12-23"].map((day, i) =>
      meeting(`b${i}`, `${day}T10:00:00Z`, `Booked ${i}`, "booked"),
    );
    draw({ meetings: booked, readBackTo: Date.parse("2026-12-21T00:00:00Z") });
    expect(screen.queryByText(/held in the past year/)).toBeNull();
  });

  it("names a silence only between meetings that were read", () => {
    const rows = [held("a", "2026-09-01T09:00:00Z"), ...year.slice(5)];
    const { past } = rhythmMeetings(rows, partial);
    expect(longestSilence(past, partial)).toEqual({
      from: "2026-09-01T09:00:00Z",
      to: "2026-11-02T09:00:00Z",
      days: 62,
    });
  });
});

describe("a meeting whose invitation was called off", () => {
  const off = meeting("off", "2026-12-24T10:00:00Z", "Lunch", "booked", {
    invitation_status: "canceling",
  });

  it("is not booked ahead and is drawn as canceled", () => {
    const { past, ahead } = rhythmMeetings([...year.slice(0, 3), off], READ);
    expect(ahead).toEqual([]);
    expect(past.map((row) => row.id)).toContain("off");
    draw({ meetings: [...year.slice(0, 3), off] });
    expect(
      screen.getByRole("button", { name: "Canceled, 24 Dec" }),
    ).toBeInTheDocument();
  });

  it("does not end a silence", () => {
    const rows = [held("a", "2026-05-01T09:00:00Z"), off];
    expect(
      longestSilence(rhythmMeetings(rows, READ).past, READ)?.to,
    ).toBeUndefined();
  });
});

it("leaves out a meeting whose start does not parse, and draws the rest", () => {
  const rows = [...year, meeting("bad", "2026-12-9T09:00:00Z", "Bad", "held")];
  expect(rhythmMeetings(rows, READ).past.map((row) => row.id)).not.toContain(
    "bad",
  );
  draw({ meetings: rows });
  expect(screen.getByText(labels.title)).toBeInTheDocument();
});

describe("the longest silence", () => {
  it("runs between two meetings that took place; a no-show does not end it", () => {
    const { past } = rhythmMeetings(year, READ);
    expect(longestSilence(past, READ)).toEqual({
      from: "2026-04-01T09:00:00Z",
      to: "2026-08-03T09:00:00Z",
      days: 124,
    });
  });

  it("runs to the read when the last meeting is the longest ago", () => {
    const rows = [
      held("a", "2026-06-01T09:00:00Z"),
      held("b", "2026-06-20T09:00:00Z"),
      held("c", "2026-07-01T09:00:00Z"),
    ];
    const { past } = rhythmMeetings(rows, READ);
    expect(longestSilence(past, READ)).toEqual({
      from: "2026-07-01T09:00:00Z",
      to: undefined,
      days: 169,
    });
  });

  it("names none shorter than a month", () => {
    const rows = [
      held("a", "2026-11-20T09:00:00Z"),
      held("b", "2026-12-01T09:00:00Z"),
      held("c", "2026-12-10T09:00:00Z"),
    ];
    expect(
      longestSilence(rhythmMeetings(rows, READ).past, READ),
    ).toBeUndefined();
  });
});

describe("the spine", () => {
  it("draws nothing when the meetings are withheld", () => {
    const { container } = draw({ withheld: true });
    expect(container).toBeEmptyDOMElement();
  });

  it("draws nothing under three meetings", () => {
    const { container } = draw({ meetings: year.slice(0, 2) });
    expect(container).toBeEmptyDOMElement();
  });

  it("heads its pane with the held count and the no-shows", () => {
    draw();
    expect(screen.getByText(labels.title)).toBeInTheDocument();
    expect(
      screen.getByText("4 held in the past year · 1 no-show"),
    ).toBeInTheDocument();
  });

  it("leaves the no-shows out when there are none", () => {
    draw({ meetings: year.filter((row) => row.id !== "m3") });
    expect(screen.getByText("4 held in the past year")).toBeInTheDocument();
  });

  it("names each meeting's outcome, never by colour alone", () => {
    draw();
    expect(
      screen.getByRole("button", { name: "Meeting, 4 May, No-show" }),
    ).toHaveAttribute("data-tone", "warning");
    expect(
      screen.getByRole("button", { name: "Meeting, 7 Sept, Canceled" }),
    ).toHaveAttribute("data-tone", "muted");
    expect(
      screen.getByRole("button", { name: "Meeting, 2 Nov" }),
    ).not.toHaveAttribute("data-tone");
  });

  it("keys the marks as meetings, each outcome it draws and the booked ring", () => {
    draw();
    const key = document.querySelector(".standing-timeline-key");
    expect(key).toHaveTextContent("MeetingsBookedNo-showCanceled");
  });

  it("writes the count on a ring that stands for several booked meetings", () => {
    const booked = ["2026-12-21", "2026-12-22", "2026-12-23"].map((day, i) =>
      meeting(`b${i}`, `${day}T10:00:00Z`, `Booked ${i}`, "booked"),
    );
    draw({ meetings: [...year.slice(0, 3), ...booked] });
    const ring = document.querySelector(
      ".standing-timeline-marker[data-counted]",
    );
    expect(ring).toHaveTextContent("3");
    expect(ring).toHaveAttribute(
      "aria-label",
      expect.stringContaining("Booked"),
    );
  });

  it("opens a narrow pane on a quarter, where a wide one opens wider", () => {
    const pressed = () =>
      screen.getByRole("button", { pressed: true }).textContent;
    draw();
    const wide = pressed();
    cleanup();
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(
          private readonly measured: (
            entries: { contentRect: { width: number } }[],
          ) => void,
        ) {}
        observe() {
          this.measured([{ contentRect: { width: 320 } }]);
        }
        disconnect() {}
      },
    );
    try {
      draw();
      expect(wide).not.toBe("Quarter");
      expect(pressed()).toBe("Quarter");
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("draws a booked meeting ahead as a marker named with its day", () => {
    draw();
    expect(
      screen.getByRole("button", { name: "Retrofit scope, 21 Dec" }),
    ).toHaveAttribute("data-kind", "ahead");
  });

  it("leads a named no-show to the chip that holds it, not to its own day", () => {
    const crowd = [
      held("c1", "2026-12-03T09:00:00Z"),
      meeting("c2", "2026-12-03T20:00:00Z", "Pricing", "no_show"),
      held("c3", "2026-12-03T22:00:00Z"),
      held("c4", "2026-12-08T09:00:00Z"),
      held("c5", "2026-12-12T09:00:00Z"),
    ];
    draw({ meetings: crowd });
    const chip = screen.getByText("3").closest("button");
    const leaders = [...document.querySelectorAll(".standing-timeline-leader")];
    expect(leaders.length).toBeGreaterThan(0);
    expect(
      leaders.map((leader) => (leader as HTMLElement).style.left),
    ).toContain(chip?.style.left);
  });

  it("names the longest silence with its length", () => {
    draw();
    expect(screen.getByText("124 days quiet")).toBeInTheDocument();
  });
});
