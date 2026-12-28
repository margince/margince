// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { forgetSeat } from "../../lib/storage";
import { reportingFixtureFrames } from "../../testing/reporting.fixtures";
import { jsonResponse } from "../../testing/story-utils";
import {
  isWeeks,
  prospectingWeeks,
} from "./analytics.overview.prospectingdata";
import { upcomingWindow } from "./analytics.overview.routes.fixtures";
import { workday, workRows } from "./analytics.overview.scenariodata";
import {
  metric,
  openOverview as open,
  prospectingEvaluation,
  readings,
} from "./analytics.overview.testkit";
import type { ReportingEvaluation } from "./reporting.model";

const originalFetch = globalThis.fetch;
beforeEach(() => forgetSeat());
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  window.location.hash = "";
});

const ADDRESS = "#/analytics/overview?overview=prospecting";
const week = reportingFixtureFrames.weekAcrossMonths;
const failed = () => jsonResponse({ title: "Unavailable", status: 503 }, 503);

// The week's answer, and the recent weeks answered on their own request.
function weekAnd(
  evaluation: ReportingEvaluation,
  weeks: ReportingEvaluation = prospectingWeeks(
    week,
    "accepted_opportunities",
    [1, 0, 3, 1, 2, 2],
  ),
) {
  return (url: URL) => (isWeeks(url) ? weeks : evaluation);
}

async function results() {
  return within(
    await screen.findByRole("region", {
      name: englishCopy["analytics.prospect.results"],
    }),
  );
}

describe("My prospecting's results", () => {
  it("leads with accepted handoffs where SDRs hand prospects on", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), { seat: "sdr" });
    const lead = await results();
    // The hero label, and the column header once the weeks chart lands.
    expect(lead.getAllByText("Accepted handoffs")[0]).toBeVisible();
    expect(
      lead.queryByText(englishCopy["analytics.sdrReading.leads_promoted"]),
    ).toBeNull();
    expect(
      lead.getByText("2", { selector: ".analytics-hero-value" }),
    ).toBeVisible();
  });

  it("leads with qualified leads where nobody hands prospects on", async () => {
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation(),
        prospectingWeeks(week, "leads_qualified", [1, 2, 0, 4, 2, 3]),
      ),
      { seat: "sdr", template: "sales" },
    );
    const lead = await results();
    // Named by the hero and again by the recent-weeks chart once it lands.
    expect(
      lead.getAllByText(englishCopy["analytics.sdrReading.leads_promoted"])[0],
    ).toBeVisible();
    expect(lead.queryByText("Accepted handoffs")).toBeNull();
    expect(lead.queryByText(/^Of 11 leads that arrived /)).toBeNull();
  });

  it("shows a measured zero without requiring arrivals in the same week", async () => {
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation([
          metric("leads_qualified", 0, { denominator: 0 }),
        ]),
        prospectingWeeks(week, "leads_qualified", [1, 2, 0, 4, 2, null]),
      ),
      { seat: "sdr", template: "sales" },
    );
    const lead = await results();
    expect(
      lead.getByText("0", { selector: ".analytics-hero-value" }),
    ).toBeVisible();
    expect(lead.queryByText(/^No lead arrived /)).toBeNull();
    const columns = await lead.findAllByRole("button", {
      name: /, Leads qualified: /,
    });
    expect(columns.at(-1)).toHaveAccessibleName(/: —$/);
  });

  it("dates the week's figure and the month's targets apart, and divides neither by the other", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), { seat: "sdr" });
    const lead = await results();
    expect(lead.queryByText(/^Handoffs accepted into a deal, /)).toBeNull();
    expect(
      lead.getByText(/^Monthly targets, 1\s*[–-]\s*30 Sept/),
    ).toBeVisible();
    // The month's own actual against the month's target, never the week's 4.
    expect(lead.getByText("Meetings held: 18 of 24")).toBeVisible();
    expect(screen.queryByText(/\b4 of 24\b/)).toBeNull();
    expect(screen.queryByText(/\b2 of 8\b/)).toBeNull();
  });

  it("says hidden targets are hidden, never that none is set", async () => {
    const hidden = { coverage: { status: "ok", withheld: true } } as const;
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation([
          metric("meetings_held", null, hidden),
          metric("accepted_opportunities", null, hidden),
        ]),
      ),
      { seat: "sdr" },
    );
    const lead = await results();
    expect(lead.getByText("Meetings held: Hidden from you")).toBeVisible();
    expect(lead.getByText("Accepted handoffs: Hidden from you")).toBeVisible();
    expect(lead.queryByText(/No monthly target set/)).toBeNull();
    expect(lead.queryByRole("link", { name: "Set targets" })).toBeNull();
  });

  it("shows a hidden target beside one it may read", async () => {
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation([
          metric("meetings_held", 4, {
            target: 24,
            target_actual: 18,
            target_delta: -6,
            attainment: 75,
          }),
          metric("accepted_opportunities", null, {
            coverage: { status: "ok", withheld: true },
          }),
        ]),
      ),
      { seat: "sdr" },
    );
    const lead = await results();
    expect(lead.getByText("Meetings held: 18 of 24")).toBeVisible();
    expect(lead.getByText("Accepted handoffs: Hidden from you")).toBeVisible();
    expect(lead.queryByText(/No monthly target set/)).toBeNull();
  });

  it("agrees with its last week, and leaves a week with no reading empty", async () => {
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation(),
        prospectingWeeks(week, "accepted_opportunities", [
          null,
          null,
          3,
          1,
          0,
          2,
        ]),
      ),
      { seat: "sdr" },
    );
    const lead = await results();
    const columns = await lead.findAllByRole("button", {
      name: /, Accepted handoffs: /,
    });
    expect(columns.at(-1)).toHaveAccessibleName(/: 2$/);
    expect(columns[0]).toHaveAccessibleName(/: —$/);
    expect(columns[4]).toHaveAccessibleName(/: 0$/);
  });

  it("says the last week counts up to now only while it is under way", async () => {
    const done = prospectingWeeks(
      week,
      "accepted_opportunities",
      [1, 0, 3, 1, 2, 2],
    );
    const caption = async (weeks: ReportingEvaluation) => {
      open(ADDRESS, weekAnd(prospectingEvaluation(), weeks), { seat: "sdr" });
      const history = within(
        await screen.findByRole("region", {
          name: englishCopy["analytics.prospect.historyTitle"],
        }),
      );
      const text = (await history.findByText(/^Week by week since /))
        .textContent;
      cleanup();
      return text;
    };
    expect(await caption(done)).not.toContain("up to now");
    const ongoing = {
      ...done,
      context: {
        ...done.context,
        interval: { ...done.context.interval, end_at: "2026-11-01T23:00:00Z" },
      },
    };
    expect(await caption(ongoing)).toContain(
      "Each handoff counts in the week it was accepted. The last week counts up to now.",
    );
  });

  it("names no outcome while the workflow is unknown, and offers the read again when it fails", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      framework: failed,
      summary: failed,
    });
    const lead = await results();
    expect(
      await lead.findByText(englishCopy["analytics.overview.workflowFailed"]),
    ).toBeVisible();
    expect(lead.getByRole("button", { name: "Retry" })).toBeVisible();
    expect(screen.queryByText("Accepted handoffs")).toBeNull();
    expect(screen.queryByText(/does not use SDR handoffs/)).toBeNull();
  });
});

describe("My prospecting's readings", () => {
  it("tells a measured zero, a hidden figure and a failed one apart", async () => {
    const shown = async (held: ReturnType<typeof metric>) => {
      open(
        ADDRESS,
        weekAnd(
          prospectingEvaluation([held, metric("accepted_opportunities", 1)]),
        ),
        { seat: "sdr" },
      );
      const strip = await readings();
      const text = strip.getAllByText(/./).map((node) => node.textContent);
      cleanup();
      return text.join("|");
    };
    const zero = await shown(metric("meetings_held", 0));
    const hidden = await shown(
      metric("meetings_held", null, {
        coverage: { status: "ok", withheld: true },
      }),
    );
    const broken = await shown(
      metric("meetings_held", null, {
        coverage: { status: "failed", withheld: false },
      }),
    );
    expect(zero).toContain(englishCopy["analytics.prospect.noMeetingsWeek"]);
    expect(hidden).toContain(englishCopy["analytics.prospect.withheld"]);
    expect(broken).toContain(englishCopy["analytics.prospect.failed"]);
    expect(new Set([zero, hidden, broken]).size).toBe(3);
  });

  it("keeps a valid median when only the unanswered count failed, and says so", async () => {
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation([
          metric("lead_first_response", 1.7),
          metric("leads_awaiting_response", null, {
            coverage: { status: "failed", withheld: false },
          }),
        ]),
      ),
      { seat: "sdr" },
    );
    const strip = await readings();
    expect(strip.getByText("1 hr 42 mins")).toBeVisible();
    expect(
      strip.getByText(englishCopy["analytics.prospect.unansweredFailed"]),
    ).toBeVisible();
  });

  it("says what is missing when too few leads were answered, and still counts who waits", async () => {
    open(
      ADDRESS,
      weekAnd(
        prospectingEvaluation([
          metric("lead_first_response", null, {
            coverage: { status: "insufficient_sample", withheld: false },
          }),
          metric("leads_awaiting_response", 3),
        ]),
      ),
      { seat: "sdr" },
    );
    const strip = await readings();
    expect(strip.getByText("—")).toBeVisible();
    expect(
      strip.getByText(englishCopy["analytics.prospect.tooFewResponses"]),
    ).toBeVisible();
    expect(strip.getByText("3 leads still waiting for a reply")).toBeVisible();
  });

  it.each(["owner", "managed_teams"] as const)(
    "counts and lists booked meetings in their own window for %s",
    async (kind) => {
      const asOf = "2026-09-25T09:00:00Z";
      const asked = open(ADDRESS, weekAnd(prospectingEvaluation()), {
        seat: "sdr",
        summary: () =>
          jsonResponse({
            as_of: asOf,
            scope: { kind },
            workflow: "qualification",
            upcoming_meetings: 1,
            upcoming_window: upcomingWindow(asOf),
          }),
        meetings: () =>
          jsonResponse({
            as_of: asOf,
            window: upcomingWindow(asOf),
            rows: [
              {
                id: "m-1",
                starts_at: "2026-09-26T10:00:00Z",
                starts_precision: "instant",
                title: "Discovery call with Orchard Freight",
                restricted: false,
                record: {
                  type: "lead",
                  id: "l-orchard",
                  label: "Orchard Freight",
                },
              },
            ],
          }),
        template: "sales",
      });
      const strip = await readings();
      expect(
        strip.getByText(englishCopy["analytics.prospect.upcoming"]),
      ).toBeVisible();
      expect(strip.getByText("Next 14 days, through 8 Oct 2026")).toBeVisible();
      const list = within(
        await screen.findByRole("region", {
          name: englishCopy["analytics.prospect.prepTitle"],
        }),
      );
      expect(
        await list.findByText("Discovery call with Orchard Freight"),
      ).toBeVisible();
      // The list is read in the window the count declared, not one from now.
      const page = asked.find(({ url }) =>
        url.pathname.endsWith("/analytics/sdr-summary/meetings"),
      )?.url.searchParams;
      expect(page?.get("window_start")).toBe(asOf);
      expect(page?.get("window_end")).toBe(upcomingWindow(asOf).end_at);
      expect(page?.get("scope_kind")).toBe(kind === "owner" ? "owner" : null);
    },
  );
});

describe("My prospecting's next moves", () => {
  it("names each move with its reason and clock, and opens its own record", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      worklist: () => jsonResponse(workday(week.clock, workRows)),
    });
    const moves = within(
      await screen.findByRole("region", { name: "Do next" }),
    );
    const open_ = await moves.findByRole("link", {
      name: "Open Call Nordhafen Logistik back about the fleet trial",
    });
    expect(open_.getAttribute("href")).toContain("/leads/");
    expect(moves.getAllByText("Overdue")[0]).toBeVisible();
    expect(moves.getByText("All 5 items in your Worklist")).toBeVisible();
  });

  it("words a deadline as the Worklist does", async () => {
    const due = { due_at: "2030-12-28T09:30:00Z", overdue: false };
    const request = {
      ...workRows[0],
      ...due,
      id: "work-request",
      source: "introduction_request",
    } as (typeof workRows)[number];
    const legal = {
      ...workRows[0],
      ...due,
      id: "work-legal",
      source: "dsr",
    } as (typeof workRows)[number];
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      worklist: () => jsonResponse(workday(week.clock, [request, legal])),
    });
    const moves = within(
      await screen.findByRole("region", { name: "Do next" }),
    );
    const said = await moves.findAllByText(/due 28 Dec(ember)? 2030/);
    expect(said).toHaveLength(2);
    expect(said[0].textContent).toMatch(/2030, \d\d:\d\d/);
    expect(said[1].textContent).not.toMatch(/\d:\d\d/);
  });

  it("says the day's whole total when a card folds several items", async () => {
    const folded = {
      ...workRows[2],
      id: "work-folded",
      title: undefined,
      batch: { key: "likely_automated", count: 8 },
    } as (typeof workRows)[number];
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      worklist: () =>
        jsonResponse(
          workday(week.clock, [workRows[0], workRows[1], folded], {
            summary: { urgent: 1, due: 2, lower_priority: 0, total: 10 },
          }),
        ),
    });
    const moves = within(
      await screen.findByRole("region", { name: "Do next" }),
    );
    expect(
      await moves.findByText("All 10 items in your Worklist"),
    ).toBeVisible();
    expect(moves.queryByText(/more in your Worklist/)).toBeNull();
    expect(moves.queryByText(/^7 /)).toBeNull();
  });

  it("reaches a concrete task from the page in two presses", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      worklist: () => jsonResponse(workday(week.clock, workRows)),
    });
    const user = userEvent.setup({ delay: null });
    const first = await screen.findByRole("link", {
      name: /^Open Call Nordhafen Logistik/,
    });
    await user.click(first);
    expect(window.location.hash).toContain("/leads/");
  });

  it("offers no move and claims no clear day when the day could not be read", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      worklist: failed,
    });
    const moves = within(
      await screen.findByRole("region", { name: "Do next" }),
    );
    expect(await moves.findByText(englishCopy["state.failed"])).toBeVisible();
    expect(
      moves.queryByText(englishCopy["analytics.sdrNothingNeedsYou"]),
    ).toBeNull();
    expect(moves.queryByRole("link", { name: /^Open / })).toBeNull();
  });
});

describe("My prospecting's handoffs", () => {
  it("shows each waiting handoff's recipient, age and state, and one sent back with its reason", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), {
      seat: "sdr",
      summary: () =>
        jsonResponse({
          as_of: week.clock,
          scope: { kind: "owner" },
          workflow: "handoff",
          handoffs: { waiting: 1, unassigned: 0, blocked: 1, returned: 1 },
          upcoming_meetings: 0,
          upcoming_window: upcomingWindow(week.clock),
        }),
      handoffs: () =>
        jsonResponse({
          as_of: week.clock,
          rows: [
            {
              id: "h-1",
              waiting_since: "2026-10-26T09:00:00Z",
              resubmitted: false,
              restricted: false,
              subject: { type: "lead", id: "l-1", label: "Bramwell Werkstatt" },
              recipient: { id: "u-2", label: "Casey Closer", active: false },
            },
          ],
        }),
      returned: () =>
        jsonResponse({
          as_of: week.clock,
          rows: [
            {
              id: "h-2",
              waiting_since: "2026-10-27T09:00:00Z",
              resubmitted: false,
              restricted: false,
              subject: {
                type: "lead",
                id: "l-2",
                label: "Lindqvist Transport",
              },
              reason: "No budget this quarter",
            },
          ],
        }),
    });
    const waiting = within(
      await screen.findByRole("region", {
        name: englishCopy["analytics.sdrWaiting"],
      }),
    );
    expect(
      await waiting.findByText(/Casey Closer can no longer act/),
    ).toBeVisible();
    expect(
      waiting.getByText(englishCopy["analytics.prospect.blocked"]),
    ).toBeVisible();
    expect(
      waiting.getByText(/^Waiting .*Casey Closer can no longer act$/),
    ).toBeVisible();
    expect(
      await waiting.findByText(/^Sent back .* ago · No budget this quarter$/),
    ).toBeVisible();
  });

  it("names the cohort its outcomes count", async () => {
    open(ADDRESS, weekAnd(prospectingEvaluation()), { seat: "sdr" });
    const cohort = within(
      await screen.findByRole("region", {
        name: englishCopy["analytics.prospect.cohortTitle"],
      }),
    );
    expect(
      await cohort.findByText(/handoffs you submitted .*, as they stand now/),
    ).toBeVisible();
    expect(
      cohort.getByText(englishCopy["analytics.prospect.cohort.waiting"]),
    ).toBeVisible();
  });
});
