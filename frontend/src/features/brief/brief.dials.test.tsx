/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  firstWeek,
  meetingRow,
  readingsDay,
  type WeeklyReview,
  waitingRow,
} from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { stubPhoneViewport } from "../../testing/shellharness";
import type { Worklist } from "../worklist/worklist.queries";
import { BriefScreen } from "./brief";
import { DAILY_PAGE_PARAM } from "./daily.pages";
import "../../testing/homepieces";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

// The dials, on the rendered page.
//
// brief.view.test.ts proves the ADDRESS resolves; none of it proves the page
// draws what the address asked for. These are about the surface: which sections
// exist under each dial, and that no combination lands on an empty page.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

beforeEach(() => {
  globalThis.location.hash = "#/home";
});

// One waiting customer, under the scopes this case is about. Built on the shared
// day so the whole answer stays in one spelling: the strip, the sentence and Do
// next are all drawn from it, and a hand-built copy here would drift from theirs
// one edited field at a time.
function worklist(
  scopeOptions: Worklist["scope_options"],
  teamWeek: Worklist["team_week"],
) {
  // The row is marked CHANGED and a source is marked UNAVAILABLE, so all three
  // morning elements above the work column actually draw. The default fixture
  // leaves both empty, and both of those elements return null on an empty one —
  // so a weekly case built on it would assert their absence over elements that
  // were never going to appear, and would keep passing if the guard broke.
  // A meeting too, so the schedule panel draws rows. An empty panel would let
  // "keeps the rail on the morning" pass over a rail that says nothing.
  const day = readingsDay({}, [
    { ...waitingRow(), changed_since_brief: true },
    meetingRow("m1", false),
  ]);
  return {
    ...day,
    scope_options: scopeOptions,
    team_week: teamWeek,
    sources_unavailable: [
      { source: "meeting", reason: "failed", category: "meetings" },
    ],
  };
}

/**
 * Stub every read the Brief fans out to, for a reader with the given scopes.
 * `teamWeek` defaults to a lead's answer whenever the scopes reach a team, so a
 * case about a read-only seat names its `none` outright.
 */
function stubBrief(
  scopeOptions: Worklist["scope_options"],
  teamWeek: Worklist["team_week"] = scopeOptions.includes("team")
    ? "teams_led"
    : "none",
  review: WeeklyReview | null = null,
) {
  return stubApi({
    "GET /worklist": () => jsonResponse(worklist(scopeOptions, teamWeek)),
    "GET /worklist/team": () =>
      jsonResponse({
        as_of: "2026-06-10T06:00:00Z",
        members: [],
        unassigned: { waiting: 0, at_risk: 0, overdue: 0 },
        truncated: false,
      }),
    "GET /weekly-reviews/latest": () =>
      review ? jsonResponse(review) : new Response(null, { status: 204 }),
    "GET /weekly-plans/current": () => new Response(null, { status: 204 }),
    "GET /teams": () =>
      jsonResponse({ data: [], page: { next_cursor: null, has_more: false } }),
  });
}

describe("the Brief's dials", () => {
  // The dial writes the address, so a reader can send what they are looking at.
  it("puts the chosen view in the address", async () => {
    const user = userEvent.setup();
    stubBrief(["mine"]);
    render(<BriefScreen />);

    await user.click(
      await screen.findByRole("button", { name: en["brief.view.weekly"] }),
    );

    await waitFor(() =>
      expect(globalThis.location.hash).toContain("view=weekly"),
    );
  });

  // And it REPLACES the entry rather than pushing one.
  //
  // Back is the key a reader presses to get out of where they are. A reader
  // turns several dials to reach one view, so pushing per turn would bury the
  // screen they arrived from under a stack of near-identical entries and Back
  // would walk them through it one dial at a time instead of out.
  //
  // app/addressstate.test.ts holds this for replaceParams itself. That proves
  // the mechanism, not that the Brief's dials go through it — a screen writing
  // location.hash directly would satisfy every other assertion in this file
  // while quietly pushing an entry per press.
  it("turns a dial without adding a history entry to press Back through", async () => {
    const user = userEvent.setup();
    stubBrief(["mine", "team"]);
    render(<BriefScreen />);

    const before = globalThis.history.length;
    await user.click(
      await screen.findByRole("button", { name: en["brief.view.weekly"] }),
    );
    await waitFor(() =>
      expect(globalThis.location.hash).toContain("view=weekly"),
    );
    await user.click(
      screen.getByRole("button", { name: en["brief.view.morning"] }),
    );
    await waitFor(() =>
      expect(globalThis.location.hash).not.toContain("view=weekly"),
    );

    expect(globalThis.history.length).toBe(before);
  });

  // A phone shows one way on instead of the pair: the report from Today, and
  // Today from the report.
  it("leads a phone to the weekly report and back", async () => {
    stubPhoneViewport();
    const user = userEvent.setup();
    stubBrief(["mine"]);
    render(<BriefScreen />);

    await user.click(
      await screen.findByRole("button", {
        name: en["brief.view.weeklyReport"],
      }),
    );
    await waitFor(() =>
      expect(globalThis.location.hash).toContain("view=weekly"),
    );
    expect(
      screen.queryByRole("button", { name: en["brief.view.weeklyReport"] }),
    ).toBeNull();
    await user.click(
      screen.getByRole("button", { name: en["brief.view.morning"] }),
    );
    await waitFor(() =>
      expect(globalThis.location.hash).not.toContain("view=weekly"),
    );
    expect(
      await screen.findByRole("button", {
        name: en["brief.view.weeklyReport"],
      }),
    ).toBeTruthy();
  });

  // The section a reader left is the one Today leads back to.
  it("keeps a phone reader's section across the weekly report", async () => {
    stubPhoneViewport();
    globalThis.location.hash = `#/home?${DAILY_PAGE_PARAM}=deals`;
    const user = userEvent.setup();
    stubBrief(["mine"]);
    render(<BriefScreen />);

    await user.click(
      await screen.findByRole("button", {
        name: en["brief.view.weeklyReport"],
      }),
    );
    await user.click(
      await screen.findByRole("button", { name: en["brief.view.morning"] }),
    );
    await waitFor(() =>
      expect(globalThis.location.hash).toBe(`#/home?${DAILY_PAGE_PARAM}=deals`),
    );
  });

  // The rail belongs to the view it is beside.
  //
  // Every panel in it answers a question about TODAY — what the day is booked
  // with, what is owed now, what arrived overnight. Under the weekly they sit
  // beside a week that closed, so the page shows a rep "Today's schedule" next
  // to a retrospective and reads as two screens overlaid.
  //
  // The work column already switches on the view. The rail did not, because it
  // is drawn once outside that branch and nothing asserted otherwise.
  it("gives the weekly its own rail, without the morning's", async () => {
    globalThis.location.hash = "#/home?view=weekly";
    stubBrief(["mine"], "none", firstWeek);
    render(<BriefScreen />);

    await screen.findByRole("group", { name: en["brief.view.label"] });
    await waitFor(() =>
      expect(
        document.querySelector(".brief-weekly-page .brief-rail"),
      ).not.toBeNull(),
    );
    // The morning's sections and its quiet line are the rail reporting on the
    // day, so none of them stands beside the week.
    expect(
      document.querySelectorAll(".page-zones-aside .brief-section"),
    ).toHaveLength(0);
    expect(document.querySelector("#brief-quiet")).toBeNull();
  });

  // A first week has no report, no weeks to step to and no plan, so no empty
  // column or landmark stands beside it.
  it("draws no weekly rail when the week has nothing to put in it", async () => {
    globalThis.location.hash = "#/home?view=weekly";
    stubBrief(["mine"]);
    render(<BriefScreen />);

    await waitFor(() =>
      expect(document.querySelector("#brief-weekly")).not.toBeNull(),
    );
    await waitFor(() =>
      expect(
        document.querySelector(".brief-weekly-page .brief-rail"),
      ).toBeNull(),
    );
    expect(screen.queryByRole("complementary")).toBeNull();
  });

  // THE READINGS AND THE LINE UNDER THEM BELONG TO THE MORNING TOO.
  //
  // The same defect as the rail, one layer up and missed when the rail was
  // fixed: the readings strip and the coverage line are drawn ABOVE the view
  // branch, so they render whatever the dial says. Both read the worklist —
  // today's queue — and the worklist is fetched unconditionally, so under the
  // weekly a rep saw today's urgent count stacked on top of a week that had
  // closed.
  it("leaves the morning's readings and coverage line off the weekly", async () => {
    globalThis.location.hash = "#/home?view=weekly";
    stubBrief(["mine"]);
    render(<BriefScreen />);

    await screen.findByRole("group", { name: en["brief.view.label"] });
    await waitFor(() =>
      expect(document.querySelector("#brief-weekly")).not.toBeNull(),
    );
    expect(screen.queryByTestId("brief-readings")).toBeNull();
    expect(document.querySelector(".brief-coverage")).toBeNull();
  });
});
