/** @vitest-environment happy-dom */
import { cleanup, render, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { GroupedTimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";
import { groupChronology } from "./timelinegroups";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function entry(
  id: string,
  kind: TimelineEntry["kind"],
  title: string,
  day: string,
  threadKey?: string,
): TimelineEntry {
  return {
    id,
    kind,
    title,
    subject: title,
    atIso: `2026-07-${day}T10:00:00Z`,
    atPrecision: "instant",
    threadKey,
    provenance: { kind: "human", self: true },
  };
}

it("keeps a thread as one row at its newest message, the older one behind its expander", async () => {
  const user = userEvent.setup();
  const groups = groupChronology([
    entry("new", "email", "Re: Pricing", "10", "thread-one"),
    entry("task", "task", "Send quote", "05"),
    entry("meeting", "meeting", "Review", "02"),
    entry("old", "email", "Pricing", "01", "thread-one"),
  ]);
  const { container } = render(
    <LocaleProvider initial="en">
      <GroupedTimelineList groups={groups} zone={browserZone()} />
    </LocaleProvider>,
  );
  const rows = container.querySelectorAll<HTMLLIElement>(
    ".timeline > li:not(.tl-day)",
  );
  expect(rows).toHaveLength(3);
  expect(within(rows[0]).getByText("2 messages")).toBeTruthy();
  expect(within(rows[1]).getByText("Send quote")).toBeTruthy();
  expect(within(rows[2]).getByText("Review")).toBeTruthy();
  const expander = within(rows[0]).getByRole("button", {
    name: englishCopy["timeline.group.earlier_one"].replace("{count}", "1"),
  });
  expect(expander.getAttribute("aria-expanded")).toBe("false");
  await user.click(expander);
  expect(
    within(rows[0])
      .getByRole("button", { name: englishCopy["timeline.group.hideEarlier"] })
      .getAttribute("aria-expanded"),
  ).toBe("true");
});
