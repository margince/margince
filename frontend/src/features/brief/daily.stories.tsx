// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { INQUIRY_FIRST_SOURCE } from "../../components/websiteinquiry.fixtures";
import type { HomeDeals } from "../../lib/homedeals";
import {
  dailyDay,
  dailyQuiet,
  dailyUnreviewed,
} from "../../testing/daily.fixtures";
import { leadRow, withLeads } from "../../testing/home.fixtures";
import { meeting } from "../../testing/meetingfixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { systemTask } from "../../testing/systemtext.fixture";
import { NewTask } from "./brief.newtask";
import { DailyEdition } from "./daily";
import { ActivityExcerpt } from "./daily.activityexcerpt";
import { DailyCalendar } from "./daily.calendar";
import { DailyCity } from "./daily.city";
import { DailyDeals } from "./daily.deals";
import { DailyRoundHead } from "./daily.drawer";
import { DailyClearDay } from "./daily.empty";
import { Kicker } from "./daily.kicker";
import { DailyLeads } from "./daily.leads";
import { dailyFront } from "./daily.model";
import { DailyOther } from "./daily.other";
import { DailyPress } from "./daily.press";
import { DailyPriority } from "./daily.priority";
import { SectionHead } from "./daily.section";
import { UpNext } from "./daily.upnext";
import { DailyWeek } from "./daily.week";
import { DailyWin } from "./daily.win";
import { DailyWordmark } from "./daily.wordmark";
import { FoldedLine } from "./home.leads";
import { rowKey } from "./home.otherdue";
import { OtherRow } from "./home.otherwork";

// Home's morning as the Daily edition: the nameplate, today's meetings, the
// newest milestone, the lead and Up next, then deals, leads and other work.
// Every story is one Home read; the deal a milestone names is read once.
const meta: Meta<{ day: HomeDeals }> = {
  title: "Shell/Home/Daily edition",
  parameters: { layout: "padded" },
  args: { day: dailyDay },
  beforeEach: ({ args }) => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(args.day),
      "GET /activities": () =>
        jsonResponse({ data: [], page: { has_more: false } }),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  render: () => (
    <DailyEdition firstName="Sam" doneForYou={null} onOpenMeeting={() => {}} />
  ),
};
export default meta;

type Story = StoryObj<{ day: HomeDeals }>;

export const FrontPage: Story = {};

export const QuietProspects: Story = {
  args: {
    day: {
      ...dailyDay,
      leads: {
        rows: [],
        folded: {
          count: 2,
          entries: [
            {
              id: "team",
              name: "Other seller",
              score: 25,
              lead_engagement: "colleague",
            },
            { id: "new", name: "Ali Example", title: "Procurement", score: 15 },
          ],
        },
      },
    },
  },
};

export const CachedLeadWithoutArrival: Story = {
  render: () => {
    const lead = leadRow("lead-1");
    Reflect.deleteProperty(lead, "arrived_at");
    return (
      <div className="daily">
        <Kicker
          rec={{
            obligation: lead.id,
            kind: "lead",
            id: lead.id,
            action: "act",
            title: lead.name,
            more: "",
            lead,
            suggestDeal: false,
          }}
        />
      </div>
    );
  },
};

export const TaskExcerpt: Story = {
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      [`GET /activities/${systemTask.id}`]: () =>
        jsonResponse({
          ...systemTask,
          subject: "Re: Agreement",
          body: "Include all subsidiaries in the agreement.",
          system_display: undefined,
        }),
    });
  },
  render: () => (
    <div className="daily">
      <ActivityExcerpt
        id={systemTask.id}
        title="Re: Agreement"
        className="daily-lead-dek"
      />
    </div>
  ),
};

/** New website leads nobody has yet: each card offers its two choices. */
export const UnassignedWebsiteLeads: Story = {
  beforeEach: ({ args }) => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }),
      [`GET /activities/${INQUIRY_FIRST_SOURCE.id}`]: () =>
        jsonResponse(INQUIRY_FIRST_SOURCE),
      "GET /home/deals": () => jsonResponse(args.day),
    });
  },
  render: ({ day }) => (
    <div className="daily">
      <DailyLeads
        data={withLeads(day, [
          leadRow("lead-1", {
            name: "Lena Vogel",
            last_inbound_id: INQUIRY_FIRST_SOURCE.id,
            company: "Alpenrad GmbH",
            unassigned: true,
          }),
          leadRow("lead-2", { name: "Jonas Keller", company: "Nordlicht AG" }),
        ])}
        read={read}
      />
    </div>
  ),
};
export const UnassignedWebsiteLeadsDark: Story = {
  ...UnassignedWebsiteLeads,
  globals: { theme: "dark" },
};
export const UnassignedWebsiteLeadsPhone: Story = {
  ...UnassignedWebsiteLeads,
  globals: { viewport: { value: "phone" } },
};

export const FrontPageDark: Story = { globals: { theme: "dark" } };

export const FrontPagePhone: Story = {
  globals: { viewport: { value: "phone" } },
};

/** No review ranks the day, so the queue's own first row leads. */
export const WithoutReview: Story = { args: { day: dailyUnreviewed } };

/** A read day with nothing in it: the clear-day band with its engraving. */
export const ClearDay: Story = { args: { day: dailyQuiet } };

export const ClearDayDark: Story = {
  args: { day: dailyQuiet },
  globals: { theme: "dark" },
};

export const ClearDayPhone: Story = {
  args: { day: dailyQuiet },
  globals: { viewport: { value: "phone" } },
};

/** Work is due but nothing leads, and no deal or lead is open: the quiet bands. */
export const NoPriorities: Story = {
  args: {
    day: {
      ...dailyQuiet,
      other_work: dailyDay.other_work.slice(0, 2),
    },
  },
};

// The review's forecast on each deal: 0% is a figure, a missing one is not drawn.
const forecastDay: HomeDeals = {
  ...dailyDay,
  review: dailyDay.review && {
    ...dailyDay.review,
    as_of: "2026-12-16T05:00:00Z",
  },
  deals: dailyDay.deals.map((row, at) =>
    at === 0 ? row : { ...row, win_probability: [0, 35, 60, 90][at % 4] },
  ),
};

/** Each deal with the win forecast the morning's review weighed it at. */
export const WithForecast: Story = { args: { day: forecastDay } };

/** No milestone: no strip above the lead and no recap beside the deals. */
export const WithoutProgress: Story = {
  args: { day: { ...dailyDay, progress: [] } },
};

/** Opens the edition on one of its section pages. */
const onPage = (page: string) => () => {
  window.location.hash = `#/?daily=${page}`;
  return () => {
    window.location.hash = "";
  };
};

/** The Deals section: every deal across the paper, without the recap. */
export const DealsSection: Story = {
  args: { day: forecastDay },
  beforeEach: onPage("deals"),
};

/** The Meetings section: its title over the day's meetings. */
export const MeetingsSection: Story = { beforeEach: onPage("meetings") };

/** A reader who may close a lead has Spam in each card's foot; a card whose review asks for it offers the deal check. */
export const LeadsSectionWithVerbs: Story = {
  args: {
    day: {
      ...dailyDay,
      leads: {
        rows: [
          leadRow("lead-1", { name: "Jonas Petersen" }),
          leadRow("lead-2", {
            name: "Mira Vogel",
            lead_intent: "buyer",
            suggest_deal: true,
            assessment_status: "review",
            assessment_reason: "The buyer asked for a quote on twelve vans.",
          }),
        ],
      },
    },
  },
  beforeEach: ({ args }) => {
    installFetchStub({
      "GET /me": meRoute({
        lead: ["read", "update", "delete"],
        deal: ["read", "create"],
      }),
      "GET /home/deals": () => jsonResponse(args.day),
      "GET /activities": () =>
        jsonResponse({ data: [], page: { has_more: false } }),
      "GET /lead-disqualify-reasons": () =>
        jsonResponse({
          data: [
            {
              id: "spam",
              active: true,
              label_key: "leadReasons.builtin.duplicate_or_spam",
              label: "Duplicate or spam",
            },
          ],
        }),
    });
    return onPage("leads")();
  },
};

/** An empty section page keeps its title over the band that says so. */
export const LeadsSectionEmpty: Story = {
  args: { day: { ...dailyDay, leads: { rows: [], dormant_count: 0 } } },
  beforeEach: onPage("leads"),
};

export const MeetingsSectionEmpty: Story = {
  args: { day: { ...dailyDay, meetings: [] } },
  beforeEach: onPage("meetings"),
};

export const NoActionDue: Story = {
  args: {
    day: {
      ...dailyDay,
      leads: {
        rows: [],
        folded: {
          count: 2,
          entries: [
            {
              id: "00000000-0000-4000-8000-000000000081",
              name: "Casey Lane",
              score: 0,
              lead_intent: "non_sales",
              assessment_status: "review",
              assessment_reason: "Casey invited you to join a panel.",
            },
            {
              id: "00000000-0000-4000-8000-000000000082",
              name: "Taylor Hill",
              score: 0,
              assessment_status: "review",
            },
          ],
        },
      },
    },
  },
};

const read = { pending: false, refreshFailed: false, onRetry: () => {} };

export const PartialRefresh: Story = {
  args: {
    day: {
      ...dailyDay,
      review: dailyDay.review && { ...dailyDay.review, coverage: "partial" },
    },
  },
  render: ({ day }) => (
    <div className="daily">
      <DailyPriority
        data={day}
        front={dailyFront(day, true)}
        pending={false}
        stale
      />
      <DailyDeals data={day} read={{ ...read, refreshFailed: true }} />
      <DailyLeads data={day} read={{ ...read, refreshFailed: true }} />
      <DailyOther data={day} read={{ ...read, refreshFailed: true }} />
    </div>
  ),
};

export const Won: Story = {
  render: ({ day }) => (
    <div className="daily">
      <DailyWin
        data={{
          ...day,
          progress: day.progress?.map((event) => ({ ...event, kind: "won" })),
        }}
      />
    </div>
  ),
};

export const MorningStrip: Story = {
  render: ({ day }) => (
    <div className="daily">
      <header className="daily-head">
        <div className="daily-plate">
          <DailyCity />
          <DailyWordmark />
          <NewTask />
        </div>
      </header>
      <DailyWeek
        meetings={day.meetings}
        section={day.sections.meetings}
        read={read}
        onOpenMeeting={() => {}}
      />
    </div>
  ),
};

// Three meetings on the next working day: two overlap, one has a long title.
const peekDay = () => {
  const day = new Date();
  do day.setDate(day.getDate() + 1);
  while (day.getDay() === 0 || day.getDay() === 6);
  return (hours: number, minutes: number) =>
    new Date(day.setHours(hours, minutes, 0, 0)).toISOString();
};
const busyDay = () => {
  const at = peekDay();
  return [
    meeting(
      "00000000-0000-4000-8000-000000000081",
      at(10, 0),
      "Pilot review",
      "booked",
    ),
    meeting(
      "00000000-0000-4000-8000-000000000082",
      at(10, 15),
      "Contract walkthrough with the buyer's legal team and procurement",
      "booked",
    ),
    meeting(
      "00000000-0000-4000-8000-000000000083",
      at(14, 0),
      "Pricing call",
      "booked",
    ),
  ];
};

/** A day with three meetings opens a peek whose rows are each a fingertip high. */
export const DayPeek: Story = {
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /activities": () =>
        jsonResponse({ data: busyDay(), page: { has_more: false } }),
    });
  },
  render: ({ day }) => (
    <div className="daily">
      <DailyWeek
        meetings={[]}
        section={day.sections.meetings}
        read={read}
        onOpenMeeting={() => {}}
      />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: the peek opens from the day itself, which no arg presses
    const trigger = await waitFor(() => {
      const day = canvasElement.querySelector<HTMLElement>(
        "button.daily-cal-cell[aria-haspopup='dialog']",
      );
      if (!day) throw new Error("no day shows more than one meeting");
      return day;
    });
    await expect(trigger).not.toHaveAttribute("title");
    await userEvent.click(trigger);
    const peek = await within(document.body).findByRole("dialog");
    const rows = peek.querySelectorAll<HTMLElement>(
      ".daily-cal-peek-row, .daily-cal-peek-all",
    );
    await expect(peek.querySelectorAll(".daily-cal-peek-row").length).toBe(3);
    for (const row of rows)
      await expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(
        44,
      );
    await expect(within(peek).getAllByText(/overlap/i).length).toBeGreaterThan(
      0,
    );
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(trigger).toHaveFocus());
  },
};
/** On a phone a press lists the day under the strip. */
export const DayPeekPhone: Story = {
  ...DayPeek,
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // state: the day is picked by a press, which no arg gives
    const strip = within(canvasElement);
    await userEvent.click(
      await strip.findByRole("button", { name: /3 meetings/ }),
    );
    await expect(
      await strip.findByRole("button", { name: /Pilot review/ }),
    ).toBeVisible();
    await expect(
      strip.getAllByRole("button", { name: /Overlap/ }).length,
    ).toBeGreaterThan(0);
  },
};

function InterruptedRound() {
  const { advice, queue } = dailyFront(dailyDay);
  return (
    <div className="daily">
      <DailyRoundHead
        round={{
          begun: true,
          rows: queue,
          total: queue.length + 1,
          cleared: null,
        }}
      />
      {advice.state === "reviewed" && advice.first && (
        <Kicker rec={advice.first} />
      )}
    </div>
  );
}
export const RoundWithMissingSource: Story = {
  render: () => <InterruptedRound />,
};

export const Later: Story = {
  render: ({ day }) => (
    <div className="daily">
      <SectionHead id="later" title="Later" />
      <FoldedLine folded={{ count: 5, next_due_at: "2026-12-19T09:00:00Z" }} />
      <ul>
        {day.other_work.map((item) => (
          <OtherRow key={rowKey(item)} item={item} onHold={() => {}} />
        ))}
      </ul>
    </div>
  ),
};
export const ClearWithArtwork: Story = {
  render: () => (
    <div className="daily">
      <DailyClearDay checkedAt={dailyQuiet.as_of} />
    </div>
  ),
};
export const PrintEdition: Story = {
  render: ({ day }) => (
    <DailyPress data={day} firstName="Sam" stale={false} onClose={() => {}} />
  ),
};

// The review also weighed three deals, so they follow the lead as Up next.
const reviewedDay: HomeDeals = {
  ...dailyDay,
  review: dailyDay.review && {
    ...dailyDay.review,
    decisions: [
      ...dailyDay.review.decisions,
      ...dailyDay.deals.slice(1, 4).map((row) => ({
        obligation: `deal:${row.id}`,
        action: "act" as const,
        headline: row.name,
        why: row.sentence?.text ?? row.name,
      })),
    ],
  },
};

const pricing = dailyDay.deals.find((deal) => deal.action?.task_id);
if (!pricing?.action?.task_id) throw new Error("Expected a deal with a task");
const pricingTask = `activity:${pricing.action.task_id}`;
const pricingDeal = `deal:${pricing.id}`;

export const LiveTaskBeforeReview: Story = {
  args: {
    day: {
      ...dailyDay,
      priority_order: [
        ...dailyDay.other_work.slice(0, 1).map((item) => ({
          obligation: `activity:${item.id}`,
          origin: "live" as const,
        })),
        { obligation: pricingTask, origin: "reviewed" },
      ],
    },
  },
};

export const PromotedCheck: Story = {
  args: {
    day: {
      ...dailyDay,
      plan: {
        mode: "personal",
        items: [
          {
            obligation: pricingDeal,
            action: "act",
            why: "Send revised pricing.",
          },
          {
            obligation: pricingTask,
            action: "check",
            why: "Confirm pricing with finance first.",
          },
        ],
      },
      priority_order: [
        { obligation: pricingTask, origin: "reviewed" },
        { obligation: pricingDeal, origin: "reviewed" },
      ],
    },
  },
};

export const PreviousPriorities: Story = {
  args: {
    day: {
      ...dailyDay,
      plan: {
        mode: "dated",
        as_of: dailyDay.as_of,
        items: dailyDay.deals.slice(0, 2).map((row) => ({
          obligation: `deal:${row.id}`,
          action: "check",
          why: row.name,
          priority_only: true,
        })),
      },
    },
  },
};
export const PreviousPrioritiesDark: Story = {
  ...PreviousPriorities,
  globals: { theme: "dark" },
};

export const ReviewedFrontPage: Story = { args: { day: reviewedDay } };
export const ReviewedFrontPageDark: Story = {
  ...ReviewedFrontPage,
  globals: { theme: "dark" },
};

/** The review's other recommendations, after the one the lead names. */
export const UpNextList: Story = {
  render: () => {
    const { advice } = dailyFront(reviewedDay);
    return (
      <div className="daily">
        {advice.state === "reviewed" && <UpNext recs={advice.upNext} />}
      </div>
    );
  },
};

function foldedPicks() {
  const { advice } = dailyFront(reviewedDay);
  const recs = advice.state === "reviewed" ? advice.upNext : [];
  return [
    ...recs,
    ...recs.map((rec) => ({ ...rec, obligation: `${rec.obligation}:again` })),
  ];
}

/** More recommendations than fit, so the list folds behind "Show more". */
export const UpNextFolded: Story = {
  play: async ({ canvasElement }) => {
    // browser: layout, only visible rows count on a narrow screen
    const shown = () =>
      [
        ...canvasElement.querySelectorAll<HTMLElement>(".daily-next-list > li"),
      ].filter((row) => row.checkVisibility()).length;
    const total = foldedPicks().length;
    const closed = shown();
    await expect(closed).toBeGreaterThan(0);
    await expect(closed).toBeLessThan(total);
    const more = await within(canvasElement).findByRole("button", {
      name: /^Show \d+ more/,
    });
    await userEvent.click(more);
    await waitFor(() => expect(shown()).toBe(total));
    await userEvent.click(more);
    await waitFor(() => expect(shown()).toBe(closed));
  },
  render: () => (
    <div className="daily">
      <UpNext recs={foldedPicks()} />
    </div>
  ),
};

// Eight meetings over the next four days, so the page always has them in range.
const comingMeetings = [
  "Pilot review",
  "Rollout planning",
  "Contract walkthrough with the buyer's legal team and procurement",
  "Security questionnaire",
  "Pricing call",
  "Onboarding kickoff",
  "Quarterly business review",
  "Renewal check-in",
].map((title, n) =>
  meeting(
    `00000000-0000-4000-8000-0000000000${91 + n}`,
    new Date(Date.now() + (n + 1) * 12 * 3_600_000).toISOString(),
    title,
    "booked",
  ),
);

/** The Meetings page: the strip's other days, from the same range read. */
export const MeetingsCalendar: Story = {
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /activities": () =>
        jsonResponse({ data: comingMeetings, page: { has_more: true } }),
    });
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the Meetings page shows every meeting, none folded away
    const canvas = within(canvasElement);
    const rows = await canvas.findAllByRole("button", {
      name: /Pilot review|Renewal check-in|Pricing call/,
    });
    await expect(rows).toHaveLength(3);
    const all = canvasElement.querySelectorAll<HTMLElement>(".daily-cal-row");
    await expect(all).toHaveLength(comingMeetings.length);
    for (const row of all) {
      await expect(row).toBeVisible();
      await expect(row.tabIndex).toBe(0);
    }
  },
  render: () => (
    <div className="daily">
      <DailyCalendar meetings={[]} onOpenMeeting={() => {}} />
    </div>
  ),
};

export const PreviousReview: Story = {
  args: {
    day: {
      ...dailyQuiet,
      plan: {
        mode: "dated",
        as_of: dailyQuiet.as_of,
        items: [
          {
            action: "check",
            obligation: "activity:00000000-0000-4000-8000-000000000016",
            why: "Check the delivery date before confirming the quote.",
          },
        ],
      },
    },
  },
};
export const WorkingPlan: Story = {
  args: { day: { ...dailyUnreviewed, plan: { mode: "working", items: [] } } },
};
