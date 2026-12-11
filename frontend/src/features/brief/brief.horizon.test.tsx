/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { useMe } from "../../lib/session";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import {
  fleetDeal,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { ActiveDeals } from "./brief.activedeals";
import { allMeetingsTimed, DayLine } from "./brief.dayline";
import { DaySchedule } from "./brief.dayschedule";
import { HorizonCard } from "./brief.horizon";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// Local wall-clock instants, so the line reads them in the zone it draws in.
const at = (hour: number, minute = 0) =>
  new Date(2026, 8, 13, hour, minute).getTime();
const meetingAt = (id: string, hour: number): WorklistItem =>
  meetingRow(id, true, new Date(at(hour)).toISOString());

describe("DayLine", () => {
  it("marks the meetings that have started", () => {
    const day = readingsDay({}, [
      meetingAt("m-9", 9),
      meetingAt("m-10", 10),
      meetingAt("m-16", 16),
    ]);
    const { container } = render(<DayLine day={day} now={at(12)} />);

    const meetings = [
      ...container.querySelectorAll<HTMLElement>(".hz-day-meeting"),
    ];
    expect(meetings.map((li) => li.classList.contains("is-past"))).toEqual([
      true,
      true,
      false,
    ]);
  });

  it("offers the next meeting's brief only where the card above does not", () => {
    const day = readingsDay({}, [meetingAt("m-10", 10), meetingAt("m-14", 14)]);
    const prepare = { name: en["worklist.verb.open_meeting_brief"] };
    const line = (briefOnCard?: string) =>
      render(
        <DayLine
          day={day}
          now={at(9)}
          onPrepareMeeting={() => undefined}
          briefOnCard={briefOnCard}
        />,
      );

    expect(line("m-14").getByRole("button", prepare)).toBeTruthy();
    cleanup();
    expect(line("m-10").queryByRole("button", prepare)).toBeNull();
  });

  it("draws nothing for a day whose meetings have no start time", () => {
    const untimed = {
      ...meetingAt("m-day", 9),
      occurred_precision: "day" as const,
    };
    const day = readingsDay({}, [untimed]);
    const { container } = render(<DayLine day={day} now={at(12)} />);

    expect(allMeetingsTimed(day)).toBe(false);
    expect(container.querySelector(".hz-day")).toBeNull();
  });

  it("keeps the list for a day that mixes timed and untimed meetings", () => {
    const untimed = {
      ...meetingAt("m-day", 9),
      occurred_precision: "day" as const,
    };
    expect(
      allMeetingsTimed(readingsDay({}, [meetingAt("m-10", 10), untimed])),
    ).toBe(false);
    expect(allMeetingsTimed(readingsDay({}, [meetingAt("m-10", 10)]))).toBe(
      true,
    );
  });
});

describe("DayLine names", () => {
  // happy-dom lays nothing out, so each face of a pill and the line are given
  // the widths a browser measures on a phone: the name has no room.
  function phoneWidths(trackWidth = 300) {
    const box = vi
      .spyOn(HTMLElement.prototype, "getBoundingClientRect")
      .mockImplementation(function (this: HTMLElement) {
        const width = { named: 400, timed: 140, bare: 60 }[
          this.dataset.face === "named" || this.dataset.face === "timed"
            ? this.dataset.face
            : "bare"
        ];
        return this.dataset.face
          ? new DOMRect(0, 100, width, 20)
          : new DOMRect(0, 0, 0, 0);
      });
    const line = vi
      .spyOn(HTMLElement.prototype, "clientWidth", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.classList.contains("hz-day-track") ? trackWidth : 0;
      });
    return () => {
      box.mockRestore();
      line.mockRestore();
    };
  }

  it("draws a name whole beside its time where it fits", () => {
    const day = readingsDay({}, [meetingAt("m-10", 10)]);
    const { container } = render(
      <DayLine day={day} now={at(9)} onOpenMeeting={() => undefined} />,
    );

    const pill = container.querySelector<HTMLElement>(".hz-day-event");
    expect(pill?.querySelector(":scope > .t-num")).not.toBeNull();
    expect(pill?.querySelector("button .sr-only")).toBeNull();
  });

  it("leaves a name with no room to the time alone, and shows it on focus", async () => {
    const restore = phoneWidths();
    try {
      const meeting = meetingAt("m-10", 10);
      const day = readingsDay({}, [meeting]);
      const title = meeting.title ?? "";
      const { container, getByRole } = render(
        <DayLine day={day} now={at(9)} onOpenMeeting={() => undefined} />,
      );

      const pill = container.querySelector<HTMLElement>(".hz-day-event");
      expect(pill?.querySelector(":scope > .t-num")).toBeNull();
      const open = getByRole("button", { name: new RegExp(title) });
      expect(open.querySelector(".t-num")?.textContent).toMatch(
        /\d{1,2}:\d{2}/,
      );
      expect(open.querySelector(".sr-only")?.textContent).toBe(title);
      fireEvent.focus(open);
      await waitFor(() => expect(getByRole("tooltip").textContent).toBe(title));
    } finally {
      restore();
    }
  });

  it("reads a dropped Needs prep badge in the time's name and tip", async () => {
    const restore = phoneWidths(100);
    try {
      const meeting = meetingRow("m-10", false, new Date(at(10)).toISOString());
      const title = meeting.title ?? "";
      const needsPrep = en["worklist.needsPrep"];
      const { container, getByRole } = render(
        <DayLine
          day={readingsDay({}, [meeting])}
          now={at(9)}
          onOpenMeeting={() => undefined}
        />,
      );

      expect(
        container.querySelector("[data-face]")?.getAttribute("data-face"),
      ).toBe("bare");
      const open = getByRole("button", { name: new RegExp(title) });
      expect(open.querySelector(".sr-only")?.textContent).toBe(
        `${title}, ${needsPrep}`,
      );
      fireEvent.focus(open);
      await waitFor(() =>
        expect(getByRole("tooltip").textContent).toBe(
          `${title} · ${needsPrep}`,
        ),
      );
    } finally {
      restore();
    }
  });
});

describe("DayLine on the reader's clock", () => {
  const percent = (element: HTMLElement | null, name: string) =>
    Number.parseFloat(element?.style.getPropertyValue(name) ?? "");

  it("places a meeting past the reader's midnight after now, not at the line's start", () => {
    // 23:00 in Saigon; the meeting starts there at 00:30 the next day.
    const day = readingsDay({}, [
      meetingRow("m-late", true, "2026-12-11T17:30:00Z"),
    ]);
    const { container } = render(
      <ViewerZoneProvider zone="Asia/Saigon">
        <DayLine day={day} now={Date.parse("2026-12-11T16:00:00Z")} />
      </ViewerZoneProvider>,
    );

    const track = container.querySelector<HTMLElement>(".hz-day-track");
    const meeting = container.querySelector<HTMLElement>(".hz-day-meeting");
    expect(percent(meeting, "--x")).toBeGreaterThan(percent(track, "--now"));
  });

  it("labels each hour where its pills sit on a daylight-saving day", () => {
    // 01:30 before Berlin's clocks go forward; the meeting is at 11:00 after.
    const day = readingsDay({}, [
      meetingRow("m-11", true, "2026-03-29T09:00:00Z"),
    ]);
    const { container } = render(
      <ViewerZoneProvider zone="Europe/Berlin">
        <DayLine day={day} now={Date.parse("2026-03-29T00:30:00Z")} />
      </ViewerZoneProvider>,
    );

    const meeting = container.querySelector<HTMLElement>(".hz-day-meeting");
    const label = [
      ...container.querySelectorAll<HTMLElement>(".hz-day-hours > span"),
    ].find((hour) => percent(hour, "--x") === percent(meeting, "--x"));
    expect(label?.textContent).toMatch(/^11/);
  });
});

describe("DayLine without a calendar", () => {
  it("says the calendar is not connected under a line of timed meetings", () => {
    stubApi({});
    const day: Worklist = {
      ...readingsDay({}, [meetingAt("m-10", 10)]),
      calendar: "not_connected",
    };
    const { container, getByText } = render(<DayLine day={day} now={at(9)} />);

    expect(container.querySelector(".hz-day")).not.toBeNull();
    expect(
      getByText(en["brief.schedule.notConnected"], { exact: false }),
    ).toBeTruthy();
  });
});

describe("DaySchedule", () => {
  it("leaves the card's foot empty on a day with no meeting", () => {
    stubApi({});
    const { container } = render(
      <DaySchedule day={readingsDay({}, [])} state="ready" />,
    );
    expect(container.textContent).toBe("");
  });

  it("says the calendar stopped syncing rather than showing a free day", () => {
    stubApi({});
    const day: Worklist = { ...readingsDay({}, []), calendar: "unreadable" };
    const { container } = render(<DaySchedule day={day} state="ready" />);

    expect(container.textContent).toContain(en["brief.schedule.unreadable"]);
    expect(container.textContent).not.toContain(en["brief.schedule.clearRest"]);
  });
});

describe("HorizonCard", () => {
  it("draws one segment per open item, the most pressing first", () => {
    const day = {
      ...readingsDay({}, []),
      summary: {
        urgent: 1,
        due: 1,
        lower_priority: 0,
        total: 3,
        buckets: { urgent: 1, due_today: 2, planned: 0, review: 0 },
      },
    };
    const { container } = render(
      <HorizonCard day={day} head={null} focus={null} />,
    );

    const segments = [...container.querySelectorAll(".hz-ring-seg")];
    expect(segments.map((segment) => segment.getAttribute("class"))).toEqual([
      "hz-ring-seg is-urgent",
      "hz-ring-seg is-due",
      "hz-ring-seg is-due",
    ]);
  });

  it("stands each of a dozen segments for a share of a fuller day", () => {
    const day = {
      ...readingsDay({}, []),
      summary: {
        urgent: 12,
        due: 0,
        lower_priority: 0,
        total: 24,
        buckets: { urgent: 12, due_today: 0, planned: 12, review: 0 },
      },
    };
    const { container } = render(
      <HorizonCard day={day} head={null} focus={null} />,
    );

    const kinds = [...container.querySelectorAll(".hz-ring-seg")].map(
      (segment) => segment.getAttribute("class"),
    );
    expect(kinds).toHaveLength(12);
    expect(kinds.filter((kind) => kind?.endsWith("is-urgent"))).toHaveLength(6);
  });

  it("opens the day's whole list when the orb is pressed", () => {
    const onOrb = vi.fn();
    const { getByRole } = render(
      <HorizonCard
        day={readingsDay({}, [])}
        onOrb={onOrb}
        head={null}
        focus={null}
      />,
    );

    fireEvent.click(getByRole("button", { name: en["brief.horizon.orb"] }));
    expect(onOrb).toHaveBeenCalledOnce();
  });

  it("opens the list its count names, and shows a bare count with nothing to open", () => {
    const onOrb = vi.fn();
    const figure = "12 items in the Worklist";
    const card = (open?: () => void) => (
      <HorizonCard
        day={readingsDay({}, [])}
        onOrb={open}
        head={null}
        focus={null}
        figure={figure}
      />
    );
    const { getByRole, rerender, queryByRole, getByText } = render(card(onOrb));

    fireEvent.click(getByRole("button", { name: figure }));
    expect(onOrb).toHaveBeenCalledOnce();
    rerender(card());
    expect(queryByRole("button", { name: figure })).toBeNull();
    expect(getByText(figure)).toBeTruthy();
  });
});

// Home reads the session before the row asks for it; the row only reuses it.
function SignedInDeals({ day }: Readonly<{ day: Worklist }>) {
  useMe();
  return <ActiveDeals day={day} enabled />;
}

describe("ActiveDeals", () => {
  it("leads with the deal the day's work names and shows one row of cards", async () => {
    const deals = ["d-1", "d-2", "d-3", "d-4", "d-5", "d-6"].map((id) => ({
      ...fleetDeal,
      id,
      name: `Deal ${id}`,
    }));
    stubApi({
      "GET /deals": () =>
        jsonResponse({ data: deals, page: { next_cursor: null } }),
      "GET /records/references": () => jsonResponse({ data: [] }),
    });
    const day = readingsDay({}, [
      {
        ...meetingAt("m-9", 9),
        subject: { type: "deal", id: "d-6", label: "Deal d-6" },
      },
    ]);
    const { container } = render(<SignedInDeals day={day} />);

    await waitFor(() =>
      expect(container.querySelectorAll(".hz-deals-row > li")).toHaveLength(5),
    );
    const first = container.querySelector(".hz-deals-row > li");
    expect(first?.textContent).toContain("Deal d-6");
    // The one the day names says why, under its stage.
    expect(container.querySelectorAll(".hz-deal-why")).toHaveLength(1);
    expect(first?.querySelector(".hz-deal-why")).not.toBeNull();
  });

  it("reads the deals unordered for a role that may not order by value", async () => {
    stubApi({
      "GET /deals": (_body, query) =>
        query.has("sort")
          ? jsonResponse(
              {
                code: "validation_error",
                details: {
                  errors: [
                    { field: "sort", code: "field_masked", message: "" },
                  ],
                },
              },
              422,
            )
          : jsonResponse({ data: [fleetDeal], page: { next_cursor: null } }),
      "GET /records/references": () => jsonResponse({ data: [] }),
    });
    const { container } = render(<SignedInDeals day={readingsDay({}, [])} />);

    await waitFor(() =>
      expect(container.querySelectorAll(".hz-deals-row > li")).toHaveLength(1),
    );
  });
});
