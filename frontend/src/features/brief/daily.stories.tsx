// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { browserZone } from "../../format/timezone";
import type { HomeDeals } from "../../lib/homedeals";
import {
  dailyDay,
  dailyQuiet,
  dailyUnreviewed,
} from "../../testing/daily.fixtures";
import { meeting } from "../../testing/meetingfixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { NewTask } from "./brief.newtask";
import { DailyEdition } from "./daily";
import { DailyPlate } from "./daily.art";
import { DailyCalendar } from "./daily.calendar";
import { DailyCity } from "./daily.city";
import { DailyDeals } from "./daily.deals";
import { DailyRoundHead } from "./daily.drawer";
import { DailyClearDay } from "./daily.empty";
import { DailyEntryLine, useEntryWhen } from "./daily.entry";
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
import { buildQueue } from "./home.queue";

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
    <DailyEdition
      dials={null}
      firstName="Sam"
      doneForYou={null}
      onOpenMeeting={() => {}}
    />
  ),
};
export default meta;

type Story = StoryObj<{ day: HomeDeals }>;

export const FrontPage: Story = {};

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

/** The Deals section: every deal across the paper, without the recap. */
export const DealsSection: Story = {
  args: { day: forecastDay },
  beforeEach: () => {
    window.location.hash = "#/?daily=deals";
    return () => {
      window.location.hash = "";
    };
  },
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
const queue = buildQueue(
  dailyDay,
  Date.parse(dailyDay.as_of),
  "en",
  browserZone(),
);

export const PartialRefresh: Story = {
  render: ({ day }) => (
    <div className="daily">
      <DailyPriority
        data={day}
        front={dailyFront(day, queue, true)}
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

function InterruptedRound() {
  const when = useEntryWhen();
  const { advice } = dailyFront(dailyDay, queue);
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
      {queue.map((entry) => (
        <DailyEntryLine key={entry.key} entry={entry} when={when} />
      ))}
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
      <DailyClearDay
        checkedAt={dailyQuiet.as_of}
        aside={<DailyPlate scene="bridge" />}
      />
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
        why: row.sentence?.text ?? row.name,
      })),
    ],
  },
};

/** The review's other recommendations, after the one the lead names. */
export const UpNextList: Story = {
  play: async ({ canvasElement }) => {
    // browser: layout, Up next folds after its limit and opens on "Show more"
    const rows = [
      ...canvasElement.querySelectorAll<HTMLElement>(".daily-next-list > li"),
    ];
    const shown = () => rows.filter((row) => row.checkVisibility()).length;
    await expect(shown()).toBeLessThan(rows.length);
    const more = [
      ...canvasElement.querySelectorAll<HTMLElement>(".daily-next-more"),
    ].find((button) => button.checkVisibility());
    if (!more) throw new Error("Up next folds rows but offers no Show more");
    await userEvent.click(more);
    await waitFor(() => expect(shown()).toBe(rows.length));
  },
  render: () => {
    const { advice } = dailyFront(reviewedDay, queue);
    return (
      <div className="daily">
        {advice.state === "reviewed" && <UpNext recs={advice.upNext} />}
      </div>
    );
  },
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
    const all = canvasElement.querySelectorAll<HTMLElement>(".daily-next-row");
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
