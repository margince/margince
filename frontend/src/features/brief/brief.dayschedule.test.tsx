/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, fireEvent } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { WorklistItem } from "../../lib/worklisttypes";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import { render, stubApi } from "../../testing/brief.testkit";
import { DayLine } from "./brief.dayline";
import { DaySchedule, SoonMeetingCue } from "./brief.dayschedule";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// Local wall-clock instants, so the line reads them in the zone it draws in.
const at = (hour: number, minute = 0) =>
  new Date(2026, 8, 13, hour, minute).getTime();
const meetingAt = (
  id: string,
  hour: number,
  minute = 0,
  prepared = true,
): WorklistItem =>
  meetingRow(id, prepared, new Date(at(hour, minute)).toISOString());

// happy-dom lays nothing out, so each face of a pill and the line get the
// widths a browser measures on a desktop card.
function desktopWidths() {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(
    function (this: HTMLElement) {
      const face = this.dataset.face;
      if (!face) return new DOMRect(0, 0, 0, 0);
      const width = face === "named" ? 400 : face === "timed" ? 140 : 60;
      return new DOMRect(0, 0, width, 20);
    },
  );
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(
    function (this: HTMLElement) {
      return this.classList.contains("hz-day-track") ? 1000 : 0;
    },
  );
}

describe("DayLine head", () => {
  it("says how soon the next meeting starts and how many are left", () => {
    const day = readingsDay({}, [
      meetingAt("m-9", 9),
      meetingAt("m-13", 13),
      meetingAt("m-16", 16),
    ]);
    const { container } = render(<DayLine day={day} now={at(12)} />);

    const caption = container.querySelector(".hz-day-lab .t-caption");
    expect(caption?.textContent).toMatch(
      new RegExp(
        `^${en["brief.schedule.nextIn"].replace("{startsIn}", ".+")} · `,
      ),
    );
    expect(caption?.textContent).toContain(
      en["brief.schedule.leftToday_other"].replace("{count}", "2"),
    );
  });

  it("drops a past meeting's readiness", () => {
    const day = readingsDay({}, [
      meetingAt("m-9", 9, 0, false),
      meetingAt("m-16", 16, 0, false),
    ]);
    const { container } = render(<DayLine day={day} now={at(12)} />);

    const [past, ahead] = container.querySelectorAll(".hz-day-meeting");
    expect(past?.textContent).not.toContain(en["worklist.needsPrep"]);
    expect(ahead?.textContent).toContain(en["worklist.needsPrep"]);
  });
});

describe("DaySchedule", () => {
  const crowded = () =>
    readingsDay({}, [
      meetingAt("m-1", 9, 0),
      meetingAt("m-2", 9, 10),
      meetingAt("m-3", 9, 20),
      meetingAt("m-4", 9, 30),
    ]);

  it("folds the meetings past three rows into one way to the list, and back", () => {
    stubApi({});
    desktopWidths();
    const { container, getByRole } = render(
      <DaySchedule day={crowded()} state="ready" now={at(8)} />,
    );

    expect(
      container.querySelectorAll(".hz-day-meeting.is-folded"),
    ).toHaveLength(1);
    fireEvent.click(
      getByRole("button", {
        name: en["brief.schedule.folded_one"].replace("{count}", "1"),
      }),
    );
    expect(container.querySelector(".hz-day")).toBeNull();
    expect(container.querySelectorAll(".rail-schedule-row")).toHaveLength(4);
    expect(document.activeElement?.closest(".rail-schedule")).not.toBeNull();
    fireEvent.click(getByRole("button", { name: en["brief.schedule.asLine"] }));
    expect(container.querySelector(".hz-day")).not.toBeNull();
  });

  it("lists the meetings where the card asks for the list", () => {
    stubApi({});
    // happy-dom runs no container query, so the card's answer is given here.
    const card = document.createElement("style");
    card.textContent = ".hz-day-form { --hz-day-form: list; }";
    document.head.append(card);
    const { container } = render(
      <DaySchedule day={crowded()} state="ready" now={at(8)} />,
    );
    card.remove();

    expect(container.querySelector(".hz-day")).toBeNull();
    expect(container.querySelectorAll(".rail-schedule-row")).toHaveLength(4);
  });
});

describe("SoonMeetingCue", () => {
  const day = readingsDay({}, [meetingAt("m-13", 13)]);
  const title = meetingAt("m-13", 13).title ?? "";

  it("names a meeting that starts within half an hour, with the way into its brief", () => {
    const { container, getByRole } = render(
      <SoonMeetingCue day={day} now={at(12, 47)} />,
    );

    expect(container.textContent).toContain(title);
    expect(
      getByRole("button", { name: en["brief.schedule.prepare"] }),
    ).toBeTruthy();
  });

  it("says nothing while the next meeting is further off or offered above", () => {
    const later = render(<SoonMeetingCue day={day} now={at(12, 15)} />);
    expect(later.container.textContent).toBe("");
    cleanup();
    const offered = render(
      <SoonMeetingCue day={day} now={at(12, 47)} briefOnCard="m-13" />,
    );
    expect(offered.container.textContent).toBe("");
  });
});
