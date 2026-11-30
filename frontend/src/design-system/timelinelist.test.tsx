// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { activityTimeline } from "./activitytimeline";
import { GroupedTimelineList, TimelineList } from "./timeline";
import type { TimelineEntry } from "./timelineentry";
import { groupChronology } from "./timelinegroups";

type Activity = components["schemas"]["Activity"];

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

describe("notes an agent logged", () => {
  const PASSPORT = "agent:0b9f3c2a-6d7e-4c1b-9a8f-1e2d3c4b5a69";

  function agentNote(
    id: string,
    body: string,
    createdBy: Activity["created_by"],
  ): Activity {
    return {
      offers_email: false,
      id,
      kind: "note",
      body,
      occurred_at: "2026-10-21T10:00:00Z",
      occurred_precision: "instant",
      is_done: false,
      source: "manual",
      captured_by: PASSPORT,
      created_at: "2026-10-21T10:00:00Z",
      updated_at: "2026-10-21T10:00:00Z",
      created_by: createdBy,
    };
  }

  it("names the colleague and the tool, and keeps the unnamed tag for an agent with nobody behind it", () => {
    inEnglish(
      <GroupedTimelineList
        zone={ZONE}
        groups={groupChronology(
          activityTimeline([
            agentNote("for-anna", "Asked for the renewal terms.", {
              actor_type: "agent",
              actor_id: PASSPORT,
              on_behalf_of_name: "Anna Weber",
              agent_client: "Claude",
            }),
            agentNote("background", "Matched the signature to the contact.", {
              actor_type: "agent",
              actor_id: PASSPORT,
            }),
          ]),
        )}
      />,
    );

    expect(screen.getByText("Made by Claude for Anna Weber")).toBeVisible();
    expect(screen.getByText(en["trust.agentUnnamed"])).toBeVisible();
  });
});
