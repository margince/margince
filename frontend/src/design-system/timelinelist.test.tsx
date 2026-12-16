// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { GroupedTimelineList, TimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";
import { groupChronology } from "./timelinegroups";

afterEach(cleanup);

const ZONE = "Europe/Berlin";

function entry(
  id: string,
  atIso: string,
  overrides: Partial<TimelineEntry>,
): TimelineEntry {
  return {
    id,
    kind: "email",
    title: "Re: Fleet renewal",
    atIso,
    atPrecision: "instant",
    provenance: { kind: "connector", connector: "gmail" },
    ...overrides,
  };
}

const inEnglish = (ui: React.ReactNode) =>
  render(<LocaleProvider initial="en">{ui}</LocaleProvider>);

describe("a run of newsletters", () => {
  it("folds into one row that names the run and shows its mails once opened", async () => {
    const user = userEvent.setup();
    const run = [
      "October issue",
      "Webinar next week",
      "September issue",
      "Product update",
    ].map((title, week) =>
      entry(
        `n${week}`,
        `2026-10-${String(28 - 7 * week).padStart(2, "0")}T08:00:00Z`,
        {
          title,
          direction: "inbound",
          bulkAttested: true,
          counterparts: "Brandt Automotive news",
        },
      ),
    );
    inEnglish(
      <GroupedTimelineList zone={ZONE} groups={groupChronology(run)} />,
    );

    expect(screen.getByText("4 newsletters")).toBeVisible();
    expect(screen.queryByText("Product update")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Open" }));

    expect(screen.getByText("Product update")).toBeVisible();
  });
});

describe("a row dated to the day", () => {
  it("shows no time of day, where a row dated to the minute shows its time", () => {
    inEnglish(
      <TimelineList
        zone={ZONE}
        entries={[
          entry("day-call", "2026-08-14T09:05:00Z", {
            kind: "call",
            title: "Call about the renewal",
            provenance: { kind: "human", self: true },
          }),
          entry("day-meeting", "2026-08-12T10:00:00Z", {
            kind: "meeting",
            title: "Site visit at the depot",
            atPrecision: "day",
            provenance: { kind: "human", self: true },
          }),
        ]}
      />,
    );

    const day = screen.getByText("Site visit at the depot").closest("li");
    const timed = screen.getByText("Call about the renewal").closest("li");
    expect(day?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
    expect(timed?.textContent).toMatch(/11:05/);
  });
});

describe("a run of withheld emails", () => {
  const held = (id: string, day: number) =>
    entry(id, `2026-10-${day}T08:00:00Z`, {
      title: "Hidden subject",
      subject: null,
      withheld: true,
      direction: "inbound",
      counterparts: "Secret Sender",
      actions: <button type="button">Ask to share {id}</button>,
    });
  const runOf = (entries: TimelineEntry[], hasMore = false) =>
    inEnglish(
      <GroupedTimelineList
        zone={ZONE}
        groups={groupChronology(entries, hasMore)}
      />,
    );

  it("shows the count only, and each email with its ask once opened", async () => {
    const user = userEvent.setup();
    runOf([held("a", 20), held("b", 19), held("c", 12)]);
    expect(screen.getByText("3 emails not shared with you")).toBeVisible();
    expect(screen.queryByText(/Ask to share/)).toBeNull();
    expect(screen.queryByText(/Secret Sender/)).toBeNull();
    await user.click(
      screen.getByRole("button", { name: "3 emails not shared with you" }),
    );
    expect(screen.getAllByText(/Ask to share/)).toHaveLength(3);
  });

  it("reads 5+ when more entries can still be loaded", () => {
    runOf([held("a", 20), held("b", 19)], true);
    expect(screen.getByText("2+ emails not shared with you")).toBeVisible();
  });

  it("opens by itself when the address names an email inside it", () => {
    const id = "11111111-1111-4111-8111-111111111111";
    window.history.replaceState(null, "", `#/companies/c1?entry=${id}`);
    runOf([held("a", 20), held(id, 19)]);
    window.history.replaceState(null, "", "#/");
    expect(screen.getAllByText(/Ask to share/)).toHaveLength(2);
  });

  it("opens when the address later names an email inside the run", () => {
    const id = "22222222-2222-4222-8222-222222222222";
    window.history.replaceState(null, "", "#/companies/c1");
    runOf([held("a", 20), held(id, 19)]);
    expect(screen.queryByText(/Ask to share/)).toBeNull();
    act(() => {
      window.history.replaceState(null, "", `#/companies/c1?entry=${id}`);
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });
    window.history.replaceState(null, "", "#/");
    expect(screen.getAllByText(/Ask to share/)).toHaveLength(2);
  });

  it("opens when a later page merges the named email into the run", () => {
    const id = "33333333-3333-4333-8333-333333333333";
    window.history.replaceState(null, "", `#/companies/c1?entry=${id}`);
    const view = (entries: TimelineEntry[]) => (
      <LocaleProvider initial="en">
        <GroupedTimelineList zone={ZONE} groups={groupChronology(entries)} />
      </LocaleProvider>
    );
    const { rerender } = render(view([held("a", 20), held("b", 19)]));
    expect(screen.queryByText(/Ask to share/)).toBeNull();
    rerender(view([held("a", 20), held("b", 19), held(id, 12)]));
    window.history.replaceState(null, "", "#/");
    expect(screen.getAllByText(/Ask to share/)).toHaveLength(3);
  });

  it("opens again when the address moves to another email of a closed run", async () => {
    const user = userEvent.setup();
    const first = "44444444-4444-4444-8444-444444444444";
    const second = "55555555-5555-4555-8555-555555555555";
    const point = (id: string) =>
      act(() => {
        window.history.replaceState(null, "", `#/companies/c1?entry=${id}`);
        window.dispatchEvent(new HashChangeEvent("hashchange"));
      });
    window.history.replaceState(null, "", `#/companies/c1?entry=${first}`);
    runOf([held(first, 20), held(second, 19)]);
    const expander = screen.getByRole("button", {
      name: "2 emails not shared with you",
    });
    await user.click(expander);
    expect(expander).toHaveAttribute("aria-expanded", "false");
    point(first);
    expect(expander).toHaveAttribute("aria-expanded", "false");
    point(second);
    window.history.replaceState(null, "", "#/");
    expect(expander).toHaveAttribute("aria-expanded", "true");
  });

  it("gives each run its own name on its expander", async () => {
    const user = userEvent.setup();
    runOf([
      held("a", 20),
      held("b", 19),
      entry("n", "2026-10-15T08:00:00Z", { kind: "note", title: "Note" }),
      held("c", 12),
      held("d", 11),
      held("e", 10),
    ]);
    const first = screen.getByRole("button", {
      name: "2 emails not shared with you",
    });
    const second = screen.getByRole("button", {
      name: "3 emails not shared with you",
    });
    expect(first).toHaveAttribute("aria-expanded", "false");
    await user.click(second);
    expect(second).toHaveAttribute("aria-expanded", "true");
    expect(first).toHaveAttribute("aria-expanded", "false");
  });
});
