// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, within } from "storybook/test";
import { Panel } from "../../design-system/panel";
import { useLocale, useT } from "../../i18n";
import { openAnalyticsSection } from "../../lib/analytics.address";
import {
  beforeHistoryWeeklyNumbers,
  firstWeek,
  narratedWeek,
  PRIOR_WEEK_START,
  partlyRecordedWeeklyNumbers,
  sharedWeeklyNumbers,
  unavailableWeeklyNumbers,
  WEEK_START,
  type WeeklyReview,
  weeklyLearnings,
  weeklyOutlook,
  weeklyScorecard,
  wholeWeek,
  zeroWeekCounts,
} from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { weeklyNumericStatus } from "./brief.numeric";
import { OutlookPanel } from "./brief.waterfall";
import { WeeklySection, WeekStepper } from "./brief.weekly";
import { FiguresTable } from "./brief.weekly.figures";
import { LearningsPanel } from "./brief.weekly.learnings";
import { WeeklyRail } from "./brief.weekly.rail";
import { ScorecardPanel } from "./brief.weekly.scorecard";
import { WeeklyWorkings } from "./brief.weekly.workings";

// The week just gone, drawn on its own.
//
// `brief.stories.tsx` documents the whole morning, and the weekly reaches a
// reader there only through whichever view the dial is on — so the panel's own
// states had no frame of their own. They are worth one, because what this panel
// draws differently is a question of what the review SAYS, and three of those
// answers are SILENCES a reader has to be able to tell apart: nobody narrated
// the week, a pass ran and found it unremarkable, and there is no review at
// all. Two of them are the same blank space unless the panel says which.
//
// The three blocks that hang off the same review — the landing, the scorecard
// and the lessons — are documented here too, each from a review already in
// hand. Each of them is drawn only when the snapshot carries its lane, so the
// section's own frames above show none of them.
//
// The scorecard and the lessons are GROUPS inside the week's panel rather than
// panels of their own, so their frames stand them in one: a titled boxed
// surface inside another panel's column reads as a second product, and a frame
// that drew one bare would document a shape the product never renders.
//
// NO SESSION ROUTE ANYWHERE BELOW, and the absence is the deliberate kind: this
// panel consults no grant and no seat, so nothing here asks for `GET /me`. A
// `meRoute` line would be a claim about a principal the surface never reads.
//
// EVERY INSTANT IS FIXED. A review built from `new Date()` documents whichever
// day the catalog was opened on, and both dates this panel prints — the week it
// names and the day each deal line closed — would then say something different
// every time somebody looked.

/**
 * The panel with both of its reads answered.
 *
 * The review and the archive index are SEPARATE reads, so each frame states
 * both: the picker only appears above a rep who has more than one week, and a
 * frame that left the index to the stub's empty page would silently be a story
 * about a rep with no archive.
 */
function weekly(review: () => Response, weeks: readonly string[]): RouteMap {
  return {
    "GET /weekly-reviews": () => jsonResponse({ weeks }),
    "GET /weekly-reviews/latest": review,
  };
}

function panel(routes: RouteMap, content: ReactNode = <WeeklySection />) {
  return () => {
    installFetchStub(routes);
    return <StoryProviders>{content}</StoryProviders>;
  };
}

/**
 * One panel of the weekly, from a review already in hand.
 *
 * The three panels below take their review as a PROP — the section above reads
 * it once and hands each of them their slice — so these frames route nothing.
 * The empty stub is still installed, because a frame that left the engine's own
 * fetch in place would let a stray read leave the iframe and resolve to
 * something that looks like an answer.
 */
function frozen(node: ReactNode) {
  return () => {
    installFetchStub({});
    return <StoryProviders>{node}</StoryProviders>;
  };
}

/** The pane a group lives in. `PanelGroupHead` names a group one level under
 *  the panel's own title, so it has no meaning outside one. */
function InTheWeeksPanel({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  return <Panel title={t("brief.panel.weekly")}>{children}</Panel>;
}

/** The forecast table, a column per period the review froze. */
function OutlookFrame({
  outlook,
}: Readonly<{ outlook: NonNullable<WeeklyReview["outlook"]> }>) {
  const { locale } = useLocale();
  return (
    <OutlookPanel
      outlook={outlook}
      locale={locale}
      onOpenForecast={() => openAnalyticsSection("forecast")}
    />
  );
}

const meta: Meta<typeof WeeklySection> = {
  title: "Shell/Home/Weekly review",
  component: WeeklySection,
};
export default meta;
type Story = StoryObj<typeof WeeklySection>;

// The Monday the panel was designed for: the sentence marked as agent-authored,
// five outcomes read across as one comparison, the other five figures as a list
// under them, and the week's closed deals last.
//
// The indigo edge is around the SENTENCE alone, and the AI badge sits beside the
// frozen mark rather than replacing it. Everything below that sentence is a
// deterministic pass over a closed week, so a tinted panel head would claim a
// model wrote the figures.
export const NarratedWeek: Story = {
  render: panel(
    weekly(() => jsonResponse(narratedWeek), [WEEK_START, PRIOR_WEEK_START]),
  ),
};

// Four tiles in the work column of a 1280px window, where the German change on
// last week is longer than a tile is wide.
export const NarrowGermanWeek: Story = {
  render: () => {
    installFetchStub(
      weekly(() => jsonResponse(narratedWeek), [WEEK_START, PRIOR_WEEK_START]),
    );
    return (
      <StoryProviders locale="de">
        <div style={{ inlineSize: "586px" }}>
          <WeeklySection />
        </div>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the change on last week wraps inside its own tile
    const strip = await within(canvasElement).findByTestId("weekly-strip");
    const badges = [...strip.querySelectorAll(".badge")];
    await expect(badges).toHaveLength(4);
    for (const badge of badges) {
      const tile = badge.closest(".brief-report-tile");
      if (!tile) throw new Error("the change stands outside a tile");
      await expect(badge.getBoundingClientRect().right).toBeLessThanOrEqual(
        tile.getBoundingClientRect().right,
      );
    }
  },
};

// The same week in the dark theme, where `--aiText` over `--aiLight` is the
// pair the dark accent lift moves first.
export const NarratedWeekDark: Story = {
  globals: { theme: "dark" },
  render: panel(
    weekly(() => jsonResponse(narratedWeek), [WEEK_START, PRIOR_WEEK_START]),
  ),
};

// The honest degrade: the week was measured and nobody narrated it. Every
// number is still there, and the panel says the sentence is missing — a rep who
// met silence instead would conclude there was nothing to remark on, when the
// truth is that no pass ran.
export const WithoutItsSentence: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({ ...narratedWeek, narrative: null, narrated_at: null }),
      [WEEK_START, PRIOR_WEEK_START],
    ),
  ),
};

// A pass that ran and found the week unremarkable: no sentence AND no notice.
// The stamp is the only thing separating this frame from the one above, which is
// exactly why both are here — on screen they differ by one line of caption.
export const QuietlyNarrated: Story = {
  render: panel(
    weekly(
      () => jsonResponse({ ...narratedWeek, narrative: null }),
      [WEEK_START, PRIOR_WEEK_START],
    ),
  ),
};

// A first week: no delta line under any slot, and no deal lines under the
// figures. A rep's first week did not stay level — it had nothing to stay level
// against, and "±0" beside every figure would claim a comparison nobody made.
export const FirstWeek: Story = {
  render: panel(weekly(() => jsonResponse(firstWeek), [WEEK_START])),
};

// A review whose activity lane answered with no days. The chart draws its key and
// no columns, and names no busiest day; it used to fail to render at all.
export const NoActivityDays: Story = {
  render: panel(
    weekly(
      () => jsonResponse({ ...narratedWeek, daily_activity: [] }),
      [WEEK_START, PRIOR_WEEK_START],
    ),
  ),
};

// A week whose wins cannot be priced. One deal in a currency with no usable
// rate makes the whole sum unanswerable — an open deal freezes no rate, and
// nothing is converted at an invented rate of 1 — so the slot falls back to the
// COUNT of deals won.
//
// The frame beside `NarratedWeek` is the point: "€96,500.00" and "3" are two
// different claims about one week, and a reader has to be able to tell which
// they are looking at without knowing the FX rules.
export const WinsCouldNotBePriced: Story = {
  render: panel(
    weekly(
      () => jsonResponse({ ...narratedWeek, pipeline: undefined }),
      [WEEK_START, PRIOR_WEEK_START],
    ),
  ),
};

// The archive: a rep with weeks behind them. The retrospective has no nav
// entry, so the stepper is the only door to a past week. The newest week offers
// an earlier one and no later one.
export const ArchiveOfWeeks: Story = {
  render: () => {
    installFetchStub(
      weekly(
        () => jsonResponse(narratedWeek),
        [WEEK_START, PRIOR_WEEK_START, "2026-06-15", "2026-06-08"],
      ),
    );
    return (
      <StoryProviders>
        <WeekStepper />
        <WeeklySection />
      </StoryProviders>
    );
  },
};

// The rep whose first Monday has not come round yet. A 204 is the answer here,
// not a failure, and the panel says so in a sentence. A page of zeroes would
// claim a week that was measured and empty.
export const NoReviewYet: Story = {
  render: panel(weekly(() => new Response(null, { status: 204 }), [])),
};

// The read refused. A failure and an absence are different facts, and this is
// the one the panel must not draw as "no review yet": nothing here says the
// week was empty, because nobody knows what the week held.
export const ReadRefused: Story = {
  render: panel(
    weekly(
      () => jsonResponse({ title: "Internal Server Error" }, 500),
      [WEEK_START],
    ),
  ),
};

// ── The week with every lane answered ───────────────────────────────────────

// The section above draws the figures; the three panels below hang off the same
// review and only appear when the snapshot carries their lane. `NarratedWeek`
// carries none of them, so the whole shape is only visible here.
export const EveryLane: Story = {
  render: panel(
    weekly(() => jsonResponse(wholeWeek), [WEEK_START, PRIOR_WEEK_START]),
  ),
};

// ── Where the week was landing ──────────────────────────────────────────────

// The frozen outlook: four figures across, a landing beside them with the
// measure that produced it, and the bridge from Monday's landing to Friday's
// under all of it. The dial moves between the three horizons the review froze.
export const Outlook: Story = {
  render: frozen(<OutlookFrame outlook={weeklyOutlook} />),
};

// No forecast was composed when the snapshot was written, said in WORDS.
//
// This is the frame the panel exists for: a team that forecast nothing and one
// that landed on nothing are different facts, and a strip of zeros would claim
// the second. Read beside `Outlook`, the difference is the whole point.
export const OutlookNotForecast: Story = {
  render: frozen(<OutlookFrame outlook={[]} />),
};

// A horizon frozen with no base currency. The figures exist as minor units and
// nothing can say what they are worth, so every slot says which absence that is
// instead of drawing the em dash a reader has to interpret — and "not forecast"
// is the honest word here, because a period nobody could price is a period
// nobody forecast.
export const OutlookWithoutACurrency: Story = {
  render: frozen(
    <OutlookFrame
      outlook={weeklyOutlook.map((one) => ({ ...one, base_currency: "" }))}
    />,
  ),
};

// ── How well the week went ──────────────────────────────────────────────────

// Both blocks, each a strip of its own. The meters under "with next step",
// "multi-threaded" and "close date sound" are all read against the same open
// count, which is what makes the three comparable at a glance.
export const Scorecard: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <ScorecardPanel scorecard={weeklyScorecard} weekStart="2026-06-01" />
    </InTheWeeksPanel>,
  ),
};

// A rep who carried no leads. The lead block is ABSENT rather than zeroed —
// zeros here would read as failure at something nobody asked of them, and that
// is the one mistake this panel must not make.
export const ScorecardDealsOnly: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <ScorecardPanel
        scorecard={{ deal: weeklyScorecard.deal }}
        weekStart="2026-06-01"
      />
    </InTheWeeksPanel>,
  ),
};

/** Both blocks of the catalog's scorecard, which a frame varying one needs
 *  narrowed: the payload's halves are each optional, because a week the server
 *  could not score in one lane carries neither zeros nor a block for it. */
function bothBlocks() {
  const { lead, deal } = weeklyScorecard;
  if (!lead || !deal) {
    throw new Error("the scorecard fixture carries a lead and a deal block");
  }
  return { lead, deal };
}

// A seat that may not read activities. The server sends the meeting figures as
// zeros and says they are withheld, so the panel draws no meeting row.
export const ScorecardMeetingsWithheld: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <ScorecardPanel
        scorecard={{
          ...bothBlocks(),
          lead: {
            ...bothBlocks().lead,
            meetings_booked: 0,
            meetings_held: 0,
            meetings_no_show: 0,
            meetings_partial_history: 0,
          },
        }}
        weekStart="2026-06-01"
        meetingsWithheld
      />
    </InTheWeeksPanel>,
  ),
};

// A clean week and an empty one. Every lead that arrived got a recorded first
// response and none breached; the row says so and claims no target met. No
// deal was open, so the three coverage cards have no denominator. One arm for
// all three, because three spellings of one absence read as three weeks.
export const ScorecardNothingToCover: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <ScorecardPanel
        scorecard={{
          lead: {
            ...bothBlocks().lead,
            arrived: 9,
            answered_in_target: 9,
            breached: 0,
          },
          deal: {
            ...bothBlocks().deal,
            open: 0,
            with_next_step: 0,
            multi_threaded: 0,
            close_date_sound: 0,
          },
        }}
        weekStart="2026-06-01"
      />
    </InTheWeeksPanel>,
  ),
};

// ── What the week taught ────────────────────────────────────────────────────

// All four shapes a learning comes in, each beside what it rests on. The
// citations are drawn rather than folded away: a claim about cause is the one
// thing on this page a reader cannot check against anything else on it.
export const Learnings: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <LearningsPanel learnings={weeklyLearnings} />
    </InTheWeeksPanel>,
  ),
};

// ── The week's workings ─────────────────────────────────────────────────────

// The five figures that are NOT the outcomes: how the queue was worked, how
// proposals were decided, what moved without closing. One meta-sized row read a
// pair at a time — the opposite of the strip's read-across claim, which is why
// it is a list and not five more cards.
export const Workings: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <WeeklyWorkings
        counts={narratedWeek.counts}
        figures={weeklyNumericStatus(undefined).figures}
      />
    </InTheWeeksPanel>,
  ),
};

// The same list when deals were counted from midweek and tasks never recorded.
export const WorkingsPartlyRecorded: Story = {
  render: frozen(
    <InTheWeeksPanel>
      <WeeklyWorkings
        counts={narratedWeek.counts}
        figures={
          weeklyNumericStatus({
            ...partlyRecordedWeeklyNumbers,
            figure_coverage: {
              ...partlyRecordedWeeklyNumbers.figure_coverage,
              tasks: beforeHistoryWeeklyNumbers.figure_coverage?.tasks,
            },
          }).figures
        }
      />
    </InTheWeeksPanel>,
  ),
};

export const GapBeforeComparison: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({
          ...wholeWeek,
          prior: { ...wholeWeek.prior, local_week_start: "2026-06-01" },
        }),
      [WEEK_START, "2026-06-01"],
    ),
  ),
};

export const CompletedUndatedWork: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({
          ...firstWeek,
          counts: {
            ...firstWeek.counts,
            tasks_completed: 3,
            tasks_due: 0,
            tasks_done: 0,
          },
        }),
      [WEEK_START],
    ),
  ),
};

export const SharedMetricDefinitions: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({ ...narratedWeek, numeric_summary: sharedWeeklyNumbers }),
      [WEEK_START],
    ),
  ),
};
export const SharedMetricsUnavailable: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({
          ...narratedWeek,
          numeric_summary: unavailableWeeklyNumbers,
        }),
      [WEEK_START],
    ),
  ),
};

// A week that closed before any source held a record: every figure says it was
// not recorded and when its records start, never a zero.
export const WeekBeforeRecordedHistory: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({
          ...firstWeek,
          counts: zeroWeekCounts,
          numeric_summary: beforeHistoryWeeklyNumbers,
        }),
      [WEEK_START],
    ),
  ),
};

// Deals counted from midweek and meetings read in part keep their numbers with
// the qualifier; leads, never recorded, say so.
export const PartlyRecordedWeek: Story = {
  render: panel(
    weekly(
      () =>
        jsonResponse({
          ...narratedWeek,
          numeric_summary: partlyRecordedWeeklyNumbers,
        }),
      [WEEK_START],
    ),
  ),
};

const leadWithheldWeek: WeeklyReview = {
  ...wholeWeek,
  leads_withheld: true,
  numeric_summary: sharedWeeklyNumbers,
  narrative: null,
  narrated_at: null,
  learnings: undefined,
  scorecard: { ...weeklyScorecard, lead: undefined },
  counts: {
    ...wholeWeek.counts,
    leads_routed: 0,
    leads_answered_in_target: 0,
    leads_breached: 0,
  },
};

const leadWithheldRoutes = weekly(
  () => jsonResponse(leadWithheldWeek),
  [WEEK_START],
);

export const LeadFiguresWithheld: Story = {
  globals: { theme: "light" },
  render: panel(leadWithheldRoutes),
};

export const LeadFiguresWithheldDark: Story = {
  ...LeadFiguresWithheld,
  globals: { theme: "dark" },
};

export const LeadFiguresTableWithheld: Story = {
  globals: { theme: "light" },
  render: frozen(
    <FiguresTable
      review={leadWithheldWeek}
      figures={weeklyNumericStatus(sharedWeeklyNumbers, true).figures}
    />,
  ),
};

export const LeadFiguresTableWithheldDark: Story = {
  ...LeadFiguresTableWithheld,
  globals: { theme: "dark" },
};

export const LeadFiguresRailWithheld: Story = {
  globals: { theme: "light" },
  render: panel(leadWithheldRoutes, <WeeklyRail />),
};

export const LeadFiguresRailWithheldDark: Story = {
  ...LeadFiguresRailWithheld,
  globals: { theme: "dark" },
};
