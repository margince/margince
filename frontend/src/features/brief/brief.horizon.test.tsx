/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { useMe } from "../../lib/session";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import {
  fleetDeal,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { ActiveDeals } from "./brief.activedeals";
import { allMeetingsTimed, DayLine, wallHourLabel } from "./brief.dayline";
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
  it("places each meeting at its start, moving a crowded one to a row of its own", () => {
    const day = readingsDay({}, [
      meetingAt("m-9", 9),
      meetingAt("m-10", 10),
      meetingAt("m-16", 16),
    ]);
    const { container } = render(<DayLine day={day} now={at(12)} />);

    const meetings = [
      ...container.querySelectorAll<HTMLElement>(".hz-day-meeting"),
    ];
    expect(meetings.map((li) => li.style.getPropertyValue("--lane"))).toEqual([
      "0",
      "1",
      "2",
    ]);
    expect(meetings.map((li) => li.classList.contains("is-past"))).toEqual([
      true,
      true,
      false,
    ]);
    // Late in the day a pill opens leftward, so it stays inside the card.
    expect(meetings.map((li) => li.getAttribute("data-edge"))).toEqual([
      null,
      null,
      "end",
    ]);
  });

  it("moves a name that opens leftward off the row of the meeting before it", () => {
    const day = readingsDay({}, [meetingAt("m-14", 14), meetingAt("m-16", 16)]);
    const { container } = render(<DayLine day={day} now={at(12)} />);

    const meetings = [
      ...container.querySelectorAll<HTMLElement>(".hz-day-meeting"),
    ];
    expect(meetings.map((li) => li.style.getPropertyValue("--lane"))).toEqual([
      "0",
      "1",
    ]);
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

describe("wallHourLabel", () => {
  it("names the wall-clock hour itself, so a summer time gap cannot shift it", () => {
    expect([2, 8, 18].map((hour) => wallHourLabel(hour, "en"))).toEqual([
      "02",
      "08",
      "18",
    ]);
  });

  it("reads the line's end at 24 as midnight instead of failing", () => {
    expect(wallHourLabel(24, "en")).toBe("00");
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
