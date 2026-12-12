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
import { WORKLIST_DRAWER_ID } from "./brief.queue";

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
    const prepare = {
      name: new RegExp(
        `^${en["brief.schedule.prepareAt"].replace("{time}", ".+")}$`,
      ),
    };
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
  // happy-dom lays nothing out, so each pill face and the line get the widths
  // a browser measures on a phone. There the name has no room.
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
  const dayOf = (
    urgent: number,
    due: number,
    planned: number,
    review = 0,
  ): Worklist => ({
    ...readingsDay({}, []),
    summary: {
      urgent,
      due,
      lower_priority: planned,
      total: urgent + due + planned + review,
      buckets: { urgent, due_today: due, planned, review },
    },
  });
  const placeText = (place: number, total: number) =>
    en["brief.horizon.place"]
      .replace("{place}", String(place))
      .replace("{total}", String(total));
  const strokes = (container: HTMLElement, selector: string) =>
    [...container.querySelectorAll(selector)].map((stroke) => ({
      kind: stroke.getAttribute("class"),
      length: Number.parseFloat(
        stroke.getAttribute("stroke-dasharray")?.split(" ")[0] ?? "",
      ),
      from: -Number.parseFloat(stroke.getAttribute("stroke-dashoffset") ?? ""),
    }));

  it("draws one segment per open item, the most pressing first", () => {
    const { container } = render(
      <HorizonCard day={dayOf(1, 2, 0)} head={null} focus={null} />,
    );

    expect(
      strokes(container, ".hz-ring-seg").map((stroke) => stroke.kind),
    ).toEqual([
      "hz-ring-seg is-urgent",
      "hz-ring-seg is-due",
      "hz-ring-seg is-due",
    ]);
  });

  it("draws a fuller day as one arc per kind, as long as its share", () => {
    const { container } = render(
      <HorizonCard day={dayOf(5, 0, 15)} head={null} focus={null} />,
    );

    const [urgent, planned] = strokes(container, ".hz-ring-seg");
    expect(strokes(container, ".hz-ring-seg")).toHaveLength(2);
    expect(urgent?.kind).toBe("hz-ring-seg is-urgent");
    expect(planned?.kind).toBe("hz-ring-seg is-planned");
    // The gap between the two is the same on each, so the shares hold 1 to 3.
    const gap = 10;
    expect((planned?.length ?? 0) + gap).toBeCloseTo(
      3 * ((urgent?.length ?? 0) + gap),
    );
  });

  it("lights the card in hand's segment where it stands, in its kind", () => {
    const { container } = render(
      <HorizonCard day={dayOf(1, 2, 0)} place={2} head={null} focus={null} />,
    );

    const [lit] = strokes(container, ".hz-ring-lit");
    const [, second] = strokes(container, ".hz-ring-seg");
    const middle = (stroke = { from: Number.NaN, length: Number.NaN }) =>
      stroke.from + stroke.length / 2;
    expect(lit?.kind).toBe("hz-ring-lit is-due");
    expect(middle(lit)).toBeCloseTo(middle(second));
    expect(container.textContent).toContain(placeText(2, 3));
  });

  it("counts the ring, the kinds and the place from one figure, review left out", () => {
    const { container } = render(
      <HorizonCard
        day={dayOf(1, 2, 3, 2)}
        place={1}
        head={null}
        focus={null}
      />,
    );

    const drawn = strokes(container, ".hz-ring-seg");
    const listed = [...container.querySelectorAll(".hz-split .t-num")].map(
      (count) => Number(count.textContent),
    );
    const sum = listed.reduce((total, count) => total + count, 0);
    expect(sum).toBe(6);
    expect(drawn).toHaveLength(sum);
    expect(
      drawn.filter((stroke) => stroke.kind?.includes("is-review")),
    ).toHaveLength(0);
    expect(container.textContent).toContain(placeText(1, sum));
  });

  it("keeps the card in hand a visible stroke on a crowded ring, and names it", () => {
    const { container, getByRole } = render(
      <HorizonCard
        day={dayOf(14, 19, 14)}
        place={1}
        head={null}
        focus={null}
      />,
    );

    const [lit] = strokes(container, ".hz-ring-lit");
    expect(lit?.length).toBeGreaterThanOrEqual(18);
    expect(
      getByRole("img", {
        name: en["brief.horizon.dialItem"]
          .replace("{place}", "1")
          .replace("{total}", "47")
          .replace("{kind}", en["brief.horizon.legend.urgent"]),
      }),
    ).toBeTruthy();
  });

  it("says nothing is open on an empty day, with a smaller dial", () => {
    const { container, getByText } = render(
      <HorizonCard day={dayOf(0, 0, 0)} head={null} focus={null} />,
    );

    expect(getByText(en["brief.horizon.empty"])).toBeTruthy();
    expect(
      container.querySelector(".hz-side")?.hasAttribute("data-empty"),
    ).toBe(true);
  });

  it("opens the Worklist from its one door, which says the drawer's state", () => {
    const onToggle = vi.fn();
    const card = (open: boolean) => (
      <HorizonCard
        day={dayOf(0, 2, 1)}
        place={1}
        door={{ open, onToggle }}
        head={null}
        focus={null}
      />
    );
    const { getByRole, rerender } = render(card(false));

    const door = getByRole("button", {
      name: en["brief.queue.show"],
      expanded: false,
      description: (text) =>
        text.includes(placeText(1, 3)) &&
        text.includes(en["brief.horizon.legend.planned"]),
    });
    expect(door.getAttribute("aria-controls")).toBe(WORKLIST_DRAWER_ID);
    fireEvent.click(door);
    expect(onToggle).toHaveBeenCalledOnce();
    rerender(card(true));
    expect(
      getByRole("button", { name: en["brief.queue.hide"], expanded: true }),
    ).toBeTruthy();
  });

  it("keeps the panel quiet when the day's read failed, and lights nothing", () => {
    const { container } = render(
      <HorizonCard day={undefined} place={1} unread head={null} focus={null} />,
    );

    expect(container.querySelector(".hz-place, .hz-side .skeleton")).toBeNull();
    expect(container.querySelector(".hz-ring-lit")).toBeNull();
    expect(container.querySelector(".hz-ring-track")).not.toBeNull();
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
