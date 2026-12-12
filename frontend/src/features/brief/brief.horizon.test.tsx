/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import bucketCases from "../../../../backend/internal/compose/attention/testdata/bucketcases.json";
import { en } from "../../i18n/en";
import { useMe } from "../../lib/session";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { meetingRow, readingsDay, taskRow } from "../../testing/brief.fixtures";
import {
  fleetDeal,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { ActiveDeals } from "./brief.activedeals";
import { allMeetingsTimed, DayLine } from "./brief.dayline";
import { DaySchedule } from "./brief.dayschedule";
import { HorizonCard, pressureOf } from "./brief.horizon";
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
    const restore = phoneWidths(1000);
    try {
      const day = readingsDay({}, [meetingAt("m-10", 10)]);
      const { container } = render(
        <DayLine day={day} now={at(9)} onOpenMeeting={() => undefined} />,
      );

      // Measured and placed: one pill is left, in the named face.
      const pills = container.querySelectorAll<HTMLElement>(".hz-day-event");
      expect(pills).toHaveLength(1);
      const [pill] = pills;
      expect(pill?.dataset.face).toBe("named");
      expect(pill?.querySelector(":scope > .t-num")).not.toBeNull();
      expect(pill?.querySelector("button .sr-only")).toBeNull();
    } finally {
      restore();
    }
  });

  it("keeps a focused pill in place while the line measures again", () => {
    const later = { ...meetingAt("m-15", 15), title: "Helio pricing call" };
    const day = readingsDay({}, [meetingAt("m-10", 10), later]);
    const line = (now: number) => (
      <DayLine day={day} now={now} onOpenMeeting={() => undefined} />
    );
    const { getByRole, rerender } = render(line(at(9, 59)));
    const open = getByRole("button", { name: /Helio pricing call/ });
    open.focus();

    // The 10:00 meeting starts, which changes what the pills measure.
    rerender(line(at(10)));
    expect(open.isConnected).toBe(true);
    expect(document.activeElement).toBe(open);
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
  type Kind = "urgent" | "due" | "planned" | "review";
  // A Focus card of one kind, with the facts the server sorts it by.
  const cardOf = (kind: Kind, id: string): WorklistItem => ({
    ...taskRow(id, `Task ${id}`),
    category: kind === "review" ? "decisions" : "tasks",
    destination: kind === "review" ? "review" : "today",
    urgent: kind === "urgent",
    due_group: kind === "due" ? "today" : "later",
  });
  const cardsOf = (kind: Kind, count: number) =>
    Array.from({ length: count }, (_, index) =>
      cardOf(kind, `${kind}-${index}`),
    );
  // The Today view counts what its kinds sum to. The Focus cards stand in the
  // ring's order unless a case names its own.
  const dayOf = (
    urgent: number,
    due: number,
    planned: number,
    review = 0,
    cards = [
      ...cardsOf("urgent", urgent),
      ...cardsOf("due", due),
      ...cardsOf("planned", planned),
    ].slice(0, 6),
  ): Worklist => ({
    ...readingsDay({}, cards, [
      {
        category: "tasks",
        considered: urgent + due + planned,
        shown: 0,
        more_available: false,
      },
      {
        category: "system",
        considered: review,
        shown: 0,
        more_available: false,
      },
    ]),
    summary: {
      urgent,
      due,
      lower_priority: planned,
      total: urgent + due + planned + review,
      buckets: { urgent, due_today: due, planned, review },
    },
  });
  const cardIn = (day: Worklist | undefined, place: number) =>
    day?.focus?.items[place - 1];
  const placeText = (place: number, total: number) =>
    en["brief.horizon.place"]
      .replace("{place}", String(place))
      .replace("{total}", String(total));
  const openText = (total: number) =>
    en["brief.horizon.open"].replace("{total}", String(total));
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
      <HorizonCard
        day={dayOf(1, 2, 0)}
        lead={cardIn(dayOf(1, 2, 0), 2)}
        head={null}
        focus={null}
      />,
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
        lead={cardIn(dayOf(1, 2, 3, 2), 1)}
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
        lead={cardIn(dayOf(14, 19, 14), 1)}
        head={null}
        focus={null}
      />,
    );

    const [lit] = strokes(container, ".hz-ring-lit");
    expect(lit?.length).toBeGreaterThanOrEqual(18);
    // Six Focus cards are not the 47 items, so no place is claimed.
    expect(container.textContent).toContain(openText(47));
    const kind = en["brief.horizon.dialKind"]
      .replace("{kind}", en["brief.horizon.legend.urgent"])
      .replace("{figure}", "14");
    expect(getByRole("img", { name: new RegExp(kind) })).toBeTruthy();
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
        lead={cardIn(dayOf(0, 2, 1), 1)}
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

  it("names no place for a Focus card the Today count does not hold", () => {
    const day = dayOf(0, 0, 1, 0, [
      cardOf("review", "a"),
      cardOf("planned", "p"),
    ]);
    const card = (place: number) => (
      <HorizonCard
        day={day}
        lead={cardIn(day, place)}
        head={null}
        focus={null}
      />
    );
    const { container, rerender } = render(card(1));

    expect(container.textContent).toContain(openText(1));
    expect(container.querySelector(".hz-ring-lit")).toBeNull();
    rerender(card(2));
    expect(container.textContent).toContain(placeText(1, 1));
    expect(container.querySelector(".hz-ring-lit")).not.toBeNull();
  });

  it("lights the card in hand in its kind and places it in the Worklist's order", () => {
    // A reminder brought a task due today ahead of the urgent item.
    const day = dayOf(1, 1, 0, 0, [
      cardOf("due", "reminded"),
      cardOf("urgent", "u"),
    ]);
    const { container, getByRole } = render(
      <HorizonCard day={day} lead={cardIn(day, 1)} head={null} focus={null} />,
    );

    expect(strokes(container, ".hz-ring-lit")[0]?.kind).toBe(
      "hz-ring-lit is-due",
    );
    expect(container.textContent).toContain(placeText(1, 2));
    expect(
      getByRole("img", {
        name: en["brief.horizon.dialItem"]
          .replace("{place}", "1")
          .replace("{total}", "2")
          .replace("{kind}", en["brief.horizon.legend.due"]),
      }),
    ).toBeTruthy();
  });

  it("states the drawer's count when the kinds sorted fewer, and leaves the rest unsorted", () => {
    const day: Worklist = {
      ...dayOf(0, 0, 2),
      counts: [
        {
          category: "tasks",
          considered: 2,
          total: 5,
          shown: 0,
          more_available: true,
        },
      ],
    };
    const { container } = render(
      <HorizonCard day={day} lead={cardIn(day, 1)} head={null} focus={null} />,
    );

    expect(container.textContent).toContain(openText(5));
    expect(
      strokes(container, ".hz-ring-seg").map((stroke) => stroke.kind),
    ).toEqual([
      "hz-ring-seg is-planned",
      "hz-ring-seg is-planned",
      "hz-ring-seg is-rest",
      "hz-ring-seg is-rest",
      "hz-ring-seg is-rest",
    ]);
    expect(container.querySelector(".hz-ring-lit")).toBeNull();
    const other = en["brief.horizon.legend.rest"];
    expect(
      [...container.querySelectorAll(".hz-split li")].map(
        (row) => row.textContent,
      ),
    ).toEqual([`${en["brief.horizon.legend.planned"]}2`, `${other}3`]);
    expect(
      container.querySelector(".hz-dial")?.getAttribute("aria-label"),
    ).toContain(
      en["brief.horizon.dialKind"]
        .replace("{kind}", other)
        .replace("{figure}", "3"),
    );
  });

  it("draws the figure unsorted when the kinds sort more than it", () => {
    const day: Worklist = {
      ...dayOf(1, 2, 0),
      counts: [
        { category: "tasks", considered: 2, shown: 0, more_available: false },
      ],
    };
    const { container } = render(
      <HorizonCard day={day} lead={cardIn(day, 1)} head={null} focus={null} />,
    );

    expect(container.textContent).toContain(openText(2));
    expect(
      strokes(container, ".hz-ring-seg").map((stroke) => stroke.kind),
    ).toEqual(["hz-ring-seg is-rest", "hz-ring-seg is-rest"]);
    expect(container.querySelector(".hz-split")?.textContent).toBe(
      `${en["brief.horizon.legend.rest"]}2`,
    );
    expect(container.querySelector(".hz-ring-lit")).toBeNull();
  });

  it("finds the card in hand by who it is in the day it is drawn over", () => {
    const day = dayOf(1, 1, 0);
    const card = (lead: WorklistItem) => (
      <HorizonCard day={day} lead={lead} head={null} focus={null} />
    );
    const due = day.focus?.items[1];
    if (!due) throw new Error("the fixture holds a due card");
    const { container, rerender } = render(card({ ...due }));

    expect(container.textContent).toContain(placeText(2, 2));
    rerender(card(cardOf("due", "gone")));
    expect(container.textContent).toContain(openText(2));
    expect(container.querySelector(".hz-ring-lit")).toBeNull();
  });

  it("states no count while a source of Today's work did not answer", () => {
    const day: Worklist = {
      ...dayOf(0, 0, 0),
      sources_unavailable: [
        { source: "task", category: "tasks", reason: "failed" },
      ],
    };
    const { container } = render(
      <HorizonCard day={day} head={null} focus={null} />,
    );

    expect(container.textContent).not.toContain(en["brief.horizon.empty"]);
    expect(container.querySelector(".hz-place, .hz-side .skeleton")).toBeNull();
    expect(
      container.querySelector(".hz-side")?.hasAttribute("data-empty"),
    ).toBe(false);
  });

  it("keeps the panel quiet when the day's read failed, and lights nothing", () => {
    const { container } = render(
      <HorizonCard
        day={undefined}
        lead={cardIn(undefined, 1)}
        unread
        head={null}
        focus={null}
      />,
    );

    expect(container.querySelector(".hz-place, .hz-side .skeleton")).toBeNull();
    expect(container.querySelector(".hz-ring-lit")).toBeNull();
    expect(container.querySelector(".hz-ring-track")).not.toBeNull();
  });
});

// The client twin of bucketOf in the attention package. Both read one table.
describe("pressureOf", () => {
  const BUCKET_OF: Readonly<Record<string, string>> = {
    urgent: "urgent",
    due: "due_today",
    planned: "planned",
    review: "review",
  };
  type Destination = NonNullable<WorklistItem["destination"]>;
  type DueGroup = NonNullable<WorklistItem["due_group"]>;
  // Every contract value, so tsc refuses a table that misses one.
  const DESTINATIONS: Readonly<Record<Destination, true>> = {
    today: true,
    review: true,
    system_health: true,
    receipt: true,
  };
  const GROUPS: Readonly<Record<DueGroup, true>> = {
    overdue: true,
    today: true,
    tomorrow: true,
    this_week: true,
    later: true,
    none: true,
  };
  const isDestination = (word: string): word is Destination =>
    Object.hasOwn(DESTINATIONS, word);
  const isGroup = (word: string | null): word is DueGroup =>
    word !== null && Object.hasOwn(GROUPS, word);

  it("reads a non-empty shared table", () => {
    expect(bucketCases.length).toBeGreaterThan(0);
  });

  it.each(bucketCases)("$name", (c) => {
    const item: WorklistItem = {
      ...taskRow("t", "Call Weber"),
      destination: isDestination(c.destination) ? c.destination : undefined,
      urgent: c.urgent,
      overdue: c.overdue,
      due_group: isGroup(c.due_group) ? c.due_group : undefined,
      due_at: c.due_at ? "2026-09-13T15:00:00Z" : undefined,
    };
    const kind = pressureOf(item);
    expect(kind && BUCKET_OF[kind]).toBe(c.bucket);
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
