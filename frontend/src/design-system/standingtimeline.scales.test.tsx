// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { en as englishCopy } from "../i18n/en";
import {
  type DayMark,
  StandingTimeline,
  type WeekDay,
} from "./standingtimeline";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const NOW = Date.parse("2026-12-15T10:40:00Z");
const DAY = "2026-12-15";

const item = (over: Partial<DayMark> & Pick<DayMark, "key">): DayMark => ({
  at: "2026-12-15T13:00:00Z",
  precision: "instant",
  kind: "task",
  side: "ours",
  what: "Task",
  title: "Send the offer",
  when: "13:00",
  ...over,
});

const meeting = (key: string, at: string, when: string): DayMark =>
  item({
    key,
    at,
    when,
    kind: "meeting",
    side: "theirs",
    what: "Meeting",
    title: `Airwallex ${when}`,
    needsPrep: true,
    action: "Open brief",
  });

const dayLine = (items: DayMark[], empty?: string, now = NOW) => (
  <StandingTimeline
    scale="day"
    label="Your day"
    day={DAY}
    now={now}
    record={UTC_ZONE}
    items={items}
    empty={empty}
  />
);

const day = (items: DayMark[], empty?: string) => render(dayLine(items, empty));

describe("a day's line", () => {
  it("keeps the 13:00 and 16:15 meetings on chips of their own", () => {
    day([
      meeting("a", "2026-12-15T13:00:00Z", "13:00"),
      meeting("b", "2026-12-15T16:15:00Z", "16:15"),
    ]);
    const first = screen.getByRole("button", { name: /Meeting, 13:00/ });
    const second = screen.getByRole("button", { name: /Meeting, 16:15/ });
    expect(first).not.toBe(second);
    expect(first).toHaveAttribute("data-prep");
    expect(first).toHaveAccessibleName(
      `Meeting, 13:00, ${englishCopy["standing.day.theirs"]}, ${englishCopy["standing.mark.notPrepared"]}`,
    );
  });

  it("gives each row's action a press of its own under a title that stays text", async () => {
    const onOpen = vi.fn();
    day([{ ...meeting("a", "2026-12-15T13:00:00Z", "13:00"), onOpen }]);
    await userEvent.click(screen.getByRole("button", { name: /13:00/ }));
    const door = await screen.findByRole("button", { name: "Open brief" });
    expect(screen.queryByRole("button", { name: /Airwallex/ })).toBeNull();
    await userEvent.click(door);
    expect(onOpen).toHaveBeenCalledOnce();
  });

  it("hands focus back to the chip once the dialog its action opened closes", async () => {
    const dialog = document.createElement("div");
    dialog.setAttribute("role", "dialog");
    const inside = document.createElement("button");
    dialog.append(inside);
    const onOpen = () => {
      document.body.append(dialog);
      inside.focus();
    };
    day([{ ...meeting("a", "2026-12-15T13:00:00Z", "13:00"), onOpen }]);
    const chip = screen.getByRole("button", { name: /13:00/ });
    await userEvent.click(chip);
    await userEvent.click(
      await screen.findByRole("button", { name: "Open brief" }),
    );
    expect(inside).toHaveFocus();
    inside.blur();
    dialog.remove();
    await waitFor(() => expect(chip).toHaveFocus());
  });

  it("gathers timed items past the stage's last hour in a Later group", async () => {
    day([
      item({ key: "now", title: "Send the offer" }),
      item({ key: "next", at: "2026-12-16T09:00:00Z", title: "Call Kestrel" }),
    ]);
    const later = screen.getByRole("button", { name: "Later · 1" });
    expect(screen.getAllByRole("button", { name: /^Task,/ })).toHaveLength(1);
    await userEvent.click(later);
    expect(await screen.findByText("Call Kestrel")).toBeVisible();
  });

  it("stacks late items at the left edge and untimed ones at the right", async () => {
    day([
      item({ key: "l1", late: true, title: "Call Brandt back" }),
      item({ key: "l2", late: true, at: "2026-12-12" }),
      item({ key: "l3", late: true }),
      item({ key: "any1", precision: "day", at: "2026-12-15" }),
      item({ key: "any2", precision: "day", at: "2026-12-15" }),
    ]);
    const late = screen.getByRole("button", { name: "Late · 3" });
    expect(screen.getByRole("button", { name: "Any time · 2" })).toBeVisible();
    await userEvent.click(late);
    expect(late).toHaveAttribute("aria-expanded", "true");
    expect(await screen.findByText("Call Brandt back")).toBeVisible();
  });

  it("dims a chip once the caller's clock has passed it", () => {
    const soon = [
      item({ key: "soon", at: "2026-12-15T10:50:00Z", when: "10:50" }),
    ];
    const { rerender } = render(dayLine(soon));
    const chip = screen.getByRole("button", { name: /10:50/ });
    expect(chip).not.toHaveAttribute("data-spent");
    rerender(dayLine(soon, undefined, NOW + 11 * 60_000));
    expect(chip).toHaveAttribute("data-spent");
  });

  it("gathers timed items before a phone's first hour in an Earlier group", async () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
      new DOMRect(0, 0, 360, 132),
    );
    day([
      item({
        key: "past",
        at: "2026-12-15T09:00:00Z",
        title: "Pellucid check-in",
      }),
      item({ key: "next", at: "2026-12-15T12:00:00Z" }),
    ]);
    const earlier = screen.getByRole("button", { name: "Earlier · 1" });
    expect(screen.getAllByRole("button", { name: /^Task,/ })).toHaveLength(1);
    await userEvent.click(earlier);
    expect(await screen.findByText("Pellucid check-in")).toBeVisible();
  });

  it("says the caller's line alone, with no axis, when the day holds nothing", () => {
    day([], "Nothing planned for today.");
    const line = screen.getByRole("group", { name: "Your day" });
    expect(line).toHaveTextContent("Nothing planned for today.");
    expect(line.querySelector(".standing-timeline-stage")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("holds the stage's place, busy and with nothing to press, while pending", () => {
    render(
      <StandingTimeline
        scale="day"
        pending
        label="Your day"
        day={DAY}
        now={NOW}
        record={UTC_ZONE}
        items={[]}
      />,
    );
    const line = screen.getByRole("group", { name: "Your day" });
    expect(line).toHaveAttribute("aria-busy", "true");
    expect(line.querySelector(".standing-timeline-stage")).not.toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });
});

const weekOf = (over: Record<number, Partial<WeekDay>> = {}): WeekDay[] =>
  Array.from({ length: 7 }, (_, index) => ({
    day: `2026-12-${String(7 + index).padStart(2, "0")}`,
    emails: 0,
    calls: 0,
    meetings: 0,
    outcomes: [],
    ...over[index],
  }));

const week = (days: WeekDay[]) =>
  render(
    <StandingTimeline
      scale="week"
      label="Last week"
      days={days}
      empty="Nothing logged last week."
    />,
  );

describe("a week's line", () => {
  it("names both halves in its key", () => {
    week(weekOf({ 0: { emails: 2 } }));
    const line = screen.getByRole("group", { name: "Last week" });
    expect(line).toHaveTextContent(englishCopy["standing.week.outcomes"]);
    expect(line).toHaveTextContent(englishCopy["standing.week.work"]);
  });

  it("says a day's work and outcomes in one line", () => {
    week(
      weekOf({
        1: {
          emails: 6,
          calls: 2,
          meetings: 1,
          outcomes: [
            {
              key: "w",
              result: "won",
              title: "Airwallex",
              amount: "€185,000",
            },
          ],
        },
      }),
    );
    expect(
      screen.getByRole("button", {
        name: "Tue · 6 emails, 2 calls, 1 meeting · Won Airwallex €185,000",
      }),
    ).toBeVisible();
  });

  it("makes no button of a day that holds nothing", () => {
    week(weekOf({ 0: { emails: 1 } }));
    expect(screen.getAllByRole("button")).toHaveLength(1);
    expect(within(screen.getByRole("group")).getByText("Sun")).toBeVisible();
  });

  it("lays out a week that fills after an empty one at the stage's own width", () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(
      new DOMRect(0, 0, 390, 132),
    );
    const { rerender } = week(weekOf());
    rerender(
      <StandingTimeline
        scale="week"
        label="Last week"
        days={weekOf({ 6: { emails: 2 } })}
        empty="Nothing logged last week."
      />,
    );
    const sunday = screen.getByRole("button", { name: /^Sun/ });
    const right =
      Number.parseFloat(sunday.style.left) +
      Number.parseFloat(sunday.style.width);
    expect(right).toBeLessThanOrEqual(390);
  });

  it("draws one line in place of the plot for an empty week", () => {
    week(weekOf());
    const line = screen.getByRole("group", { name: "Last week" });
    expect(line).toHaveTextContent("Nothing logged last week.");
    expect(line.querySelector(".standing-timeline-stage")).toBeNull();
  });
});
