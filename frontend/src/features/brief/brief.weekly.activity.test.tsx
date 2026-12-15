/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { UTC_ZONE } from "../../format/timezone";
import { en } from "../../i18n/en";
import { firstWeek, narratedWeek } from "../../testing/brief.fixtures";
import { render } from "../../testing/brief.testkit";
import { weekLine } from "../../testing/brief.weekfixtures";
import {
  carriesWork,
  showsWeekZoom,
  WeekZoom,
  weekDays,
} from "./brief.weekly.activity";

afterEach(cleanup);

describe("the week zoom's days", () => {
  it("runs Monday to Sunday of the reported week with the work counted per day", () => {
    const days = weekDays(narratedWeek, "en", UTC_ZONE);
    expect(days.map((day) => day.day)).toEqual([
      "2026-06-29",
      "2026-06-30",
      "2026-07-01",
      "2026-07-02",
      "2026-07-03",
      "2026-07-04",
      "2026-07-05",
    ]);
    expect(days[3]).toMatchObject({ emails: 22, calls: 5, meetings: 2 });
  });

  it("puts each listed deal on the company day it closed or moved", () => {
    const days = weekDays(narratedWeek, "en", UTC_ZONE);
    expect(days[3]?.outcomes.map((outcome) => outcome.result)).toEqual(["won"]);
    expect(days[4]?.outcomes[0]?.title).toBe("Aster Handel — Kassensystem");
    expect(days[2]?.outcomes[0]?.result).toBe("moved");
  });

  it("names a deal's closing amount in whole units", () => {
    const review = {
      ...narratedWeek,
      deals: [
        {
          ...narratedWeek.deals[0],
          deal_id: "01a04000-0000-7000-8000-00000000000b",
          label: "Weber Rahmenvertrag",
          outcome: "won" as const,
          occurred_at: "2026-07-02T14:00:00Z",
          amount_minor_at_close: 18_500_049,
          currency_at_close: "EUR",
        },
      ],
    };
    expect(weekDays(review, "en", UTC_ZONE)[3]?.outcomes[0]?.amount).toBe(
      "€185,000",
    );
  });

  it("stands a deal stamped outside the week on the nearest end of it", () => {
    const stamped = (occurred_at: string) => ({
      ...narratedWeek,
      deals: [{ ...narratedWeek.deals[0], occurred_at }],
    });
    const before = weekDays(stamped("2026-06-28T10:00:00Z"), "en", UTC_ZONE);
    const after = weekDays(stamped("2026-07-06T10:00:00Z"), "en", UTC_ZONE);
    expect(before[0]?.outcomes).toHaveLength(1);
    expect(after[6]?.outcomes).toHaveLength(1);
    expect(before.flatMap((day) => day.outcomes)).toHaveLength(1);
  });

  it("counts no work on a review that carries no days", () => {
    const days = weekDays(firstWeek, "en", UTC_ZONE);
    expect(days).toHaveLength(7);
    expect(
      days.every((day) => day.emails + day.calls + day.meetings === 0),
    ).toBe(true);
  });
});

describe("whether the week zoom has days of work", () => {
  it("is carried by a review with its days and not by one without", () => {
    expect(carriesWork(narratedWeek)).toBe(true);
    expect(carriesWork(firstWeek)).toBe(false);
    expect(carriesWork({ ...narratedWeek, daily_activity: [] })).toBe(false);
  });

  it("is left out for a week with no deal and no counted work", () => {
    expect(showsWeekZoom(firstWeek)).toBe(false);
    expect(showsWeekZoom({ ...firstWeek, meetings_withheld: true })).toBe(
      false,
    );
    const idle = narratedWeek.daily_activity?.map((day) => ({
      ...day,
      emails_sent: 0,
      calls_logged: 0,
      meetings_held: 0,
    }));
    expect(
      showsWeekZoom({ ...narratedWeek, deals: [], daily_activity: idle }),
    ).toBe(false);
    expect(showsWeekZoom({ ...narratedWeek, deals: [] })).toBe(true);
    expect(
      showsWeekZoom({
        ...narratedWeek,
        daily_activity: undefined,
        meetings_withheld: true,
      }),
    ).toBe(true);
  });
});

describe("the week zoom", () => {
  it("draws the outcomes alone, with no work side, over a review without days", () => {
    render(
      <WeekZoom review={{ ...narratedWeek, daily_activity: undefined }} />,
    );
    expect(screen.getByText(en["standing.week.outcomes"])).toBeTruthy();
    expect(screen.queryByText(en["standing.week.work"])).toBeNull();
  });

  it("says the empty week in one line instead of drawing it", () => {
    render(<WeekZoom review={firstWeek} />);
    expect(
      screen.getByText(weekLine(en["brief.weekly.zoom.empty"])),
    ).toBeTruthy();
    expect(screen.queryByText(en["standing.week.outcomes"])).toBeNull();
  });

  it("names both halves over a week with something in it", () => {
    render(<WeekZoom review={narratedWeek} />);
    expect(screen.getByText(en["standing.week.outcomes"])).toBeTruthy();
    expect(screen.getByText(en["standing.week.work"])).toBeTruthy();
  });
});
