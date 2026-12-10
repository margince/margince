/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { GroupedTimelineList, TimelineList } from "./timeline";
import type { TimelineEntry, TimelineGroup } from "./timelineentry";

afterEach(cleanup);

const render = (ui: ReactNode) =>
  rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);

function note(id: string, atIso: string): TimelineEntry {
  return {
    id,
    kind: "note",
    title: `Note ${id}`,
    atIso,
    atPrecision: "instant",
    provenance: { kind: "human", self: false },
  };
}

function single(entry: TimelineEntry): TimelineGroup {
  return { id: entry.id, kind: "single", entries: [entry], partial: false };
}

// What each row's gutter shows on screen, past the day kept for a screen reader.
function shownTimes(container: HTMLElement): string[] {
  return [...container.querySelectorAll(".tl-when")].map((when) =>
    [...when.childNodes]
      .filter((node) => node.nodeType === Node.TEXT_NODE)
      .map((node) => node.textContent)
      .join(""),
  );
}

// The list's items in order: a day's heading by its words, a row as "row".
function itemsInOrder(container: HTMLElement): string[] {
  return [...container.querySelectorAll(".timeline > li")].map((item) =>
    item.classList.contains("tl-day") ? (item.textContent ?? "") : "row",
  );
}

describe("the date gutter", () => {
  it("prints a day once, as the heading over the first of its rows", () => {
    const { container } = render(
      <TimelineList
        zone={browserZone()}
        entries={[
          note("c", "2026-07-03T13:00:00Z"),
          note("b", "2026-07-03T11:00:00Z"),
          note("a", "2026-07-01T11:00:00Z"),
        ]}
      />,
    );
    const [firstDay, , , secondDay] = itemsInOrder(container);
    expect(itemsInOrder(container)).toEqual([
      firstDay,
      "row",
      "row",
      secondDay,
      "row",
    ]);
    expect(firstDay).not.toBe("");
    expect(secondDay).not.toBe(firstDay);
    expect(shownTimes(container).every((time) => time !== "")).toBe(true);
  });

  it("keeps the day on every row for a screen reader, and hides the heading from it", () => {
    const { container } = render(
      <GroupedTimelineList
        zone={browserZone()}
        groups={[
          single(note("b", "2026-07-03T13:00:00Z")),
          single(note("a", "2026-07-03T11:00:00Z")),
        ]}
      />,
    );
    const spoken = [...container.querySelectorAll(".tl-when .sr-only")].map(
      (day) => day.textContent,
    );
    expect(spoken).toHaveLength(2);
    expect(spoken[0]).not.toBe("");
    expect(spoken[1]).toBe(spoken[0]);
    expect(container.querySelectorAll(".tl-day")).toHaveLength(1);
    expect(
      container.querySelector(".tl-day")?.getAttribute("aria-hidden"),
    ).toBe("true");
  });
});

describe("an email row", () => {
  it("says whose move it is once, and prints its time once", () => {
    const at = "2026-07-03T10:00:00Z";
    const { container } = render(
      <GroupedTimelineList
        zone={browserZone()}
        groups={[
          single({
            id: "m1",
            kind: "email",
            title: "Re: Renewal",
            atIso: at,
            atPrecision: "instant",
            provenance: { kind: "connector", connector: "gmail" },
            direction: "inbound",
            emailSummary: {
              activity_id: "m1",
              occurred_at: at,
              occurred_precision: "instant",
              direction: "inbound",
              counterparty: "Ida Keller",
              attachment_count: 0,
              move: "needs_reply",
              display_status: "team",
              version: 1,
            },
          }),
        ]}
      />,
    );
    expect(screen.getAllByText("Needs reply")).toHaveLength(1);
    expect(screen.getByText("Needs reply").closest(".badge")).not.toBeNull();
    expect(container.querySelector(".emailentry__when")).toBeNull();
    const [time] = shownTimes(container);
    expect(shownTimes(container)).toHaveLength(1);
    expect(time).not.toBe("");
    expect(container.textContent?.split(time ?? "").length).toBe(2);
  });
});
