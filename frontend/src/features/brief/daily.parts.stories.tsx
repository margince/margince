// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { userEvent, within } from "storybook/test";
import type { HomeDealRow } from "../../lib/homedeals";
import { useRowWords } from "../../lib/rowwords";
import { dailyDay } from "../../testing/daily.fixtures";
import { leadRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DailyColophon } from "./daily.colophon";
import { DayLine } from "./daily.dayline";
import { FrontDeal, PageDeal } from "./daily.dealrows";
import { DueMark } from "./daily.due";
import { LeadCard } from "./daily.leads.rows";
import type { CalendarMeeting } from "./daily.week.range";
import { HomeForecast } from "./home.forecast";
import { homePriorities } from "./home.queue";
import { useHomeLeadScore } from "./homeleadscore";
import "./daily.css";

// The parts the pages of the Daily share, each on its own.
const meta: Meta = {
  title: "Shell/Home/Daily parts",
  parameters: { layout: "padded" },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(dailyDay),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="daily">
          <div className="daily-page">
            <Story />
          </div>
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

const at = (hour: number, minutes: number | null, id: string) =>
  ({
    id,
    at: `2026-12-10T${String(hour).padStart(2, "0")}:00:00Z`,
    precision: "instant",
    title: id,
    minutes,
  }) satisfies CalendarMeeting;

/** A day with three meetings, two of them at once; a free one; one not read. */
export const DayLines: Story = {
  render: () => (
    <div style={{ inlineSize: "12rem" }}>
      <DayLine
        meetings={[at(8, 60, "Review"), at(12, 90, "Call"), at(12, 30, "Demo")]}
        nextId="Call"
        now={Date.parse("2026-12-10T09:30:00Z")}
      />
      <DayLine meetings={[]} nextId={undefined} now={0} />
      <DayLine meetings={null} nextId={undefined} now={0} />
    </div>
  ),
};
export const DayLinesDark: Story = { ...DayLines, globals: { theme: "dark" } };

/** The day's deals, each with a chance the live read gave. */
const scored: HomeDealRow[] = dailyDay.deals.map((row, n) => ({
  ...row,
  win_probability: [70, 40, 10][n % 3],
}));

function Rows({ page }: Readonly<{ page: boolean }>) {
  const words = useRowWords();
  const [opened, setOpened] = useState<ReadonlySet<string>>(new Set());
  const Row = page ? PageDeal : FrontDeal;
  return (
    <ul className="daily-deal-list">
      {scored.map((row) => (
        <Row
          key={row.id}
          row={row}
          kit={{
            words,
            opened,
            priorities: homePriorities(dailyDay),
            facts: new Map(),
            told: new Set(),
            linked: undefined,
            toggle: (id) => setOpened(new Set(opened.has(id) ? [] : [id])),
          }}
        />
      ))}
    </ul>
  );
}
/** The front page's row: a name, an amount, the chance and the closing day. */
export const DealRows: Story = { render: () => <Rows page={false} /> };
export const DealRowsPhone: Story = { ...DealRows, tags: ["uat-phone"] };
/** The Deals page's row says what to do as well. */
export const DealPageRows: Story = { render: () => <Rows page /> };

/** A lead's card with its potential in words. */
export const Lead: Story = {
  render: () => (
    <LeadCard
      full
      row={leadRow("l-1", {
        name: "Hanna Hot",
        company: "Hotwerk",
        score: 90,
        score_reason: "Asked for prices twice this week.",
      })}
    />
  ),
};

function LeadScore() {
  const { mark } = useHomeLeadScore(
    leadRow("l-2", { score: 45, score_reason: "No call yet." }),
    false,
    "print",
  );
  return mark;
}
/** The two scores as the paper prints them; each opens its reason. */
export const Scores: Story = {
  render: () => {
    const row = scored[0];
    return (
      <div style={{ display: "grid", gap: "var(--space-4)" }}>
        {row && <HomeForecast row={row} words="plain" />}
        {row && <HomeForecast row={row} words="meter" />}
        <LeadScore />
      </div>
    );
  },
  play: async () => {
    // state: the reason opens on focus, which no arg gives
    await userEvent.tab();
    await within(document.body).findByRole("tooltip");
  },
};

/** When a row is due: in time, late, and with the reader's own task. */
export const DueMarks: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      <DueMark text="15:00" />
      <DueMark text="Dec 8" overdue />
      <DueMark text="today" own />
      <DueMark text={undefined} own />
    </div>
  ),
};

/** The foot of the page: whose edition it is, who wrote it and the ways on. */
export const Foot: Story = {
  render: () => <DailyColophon firstName="Sam" data={dailyDay} />,
};
/** Last week has no newspaper PDF. */
export const FootOfLastWeek: Story = {
  render: () => <DailyColophon firstName="Sam" />,
};
