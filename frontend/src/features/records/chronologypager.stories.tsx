// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Card } from "../../design-system/atoms";
import { GroupedTimelineList } from "../../design-system/timeline";
import type { TimelineEntry } from "../../design-system/timelineentry";
import { groupChronology } from "../../design-system/timelinegroups";
import { stable } from "../../format/collate";
import { UTC_ZONE } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import {
  ChronologyPager,
  HistoryStart,
  type PagedRead,
} from "./chronologypager";

const ZONE = UTC_ZONE;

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

// A long thread folds to one row at its newest message; a withheld message
// keeps its place without its words.
const thread = [
  "Can you hold the price until Friday?",
  "We can hold it until Friday noon.",
  "Thanks. Legal wants one more read of clause 4.",
  "Clause 4 is unchanged from last year.",
  "Then we sign on Thursday.",
  "Here is the signed copy.",
].map((body, index) =>
  entry(
    `m${index}`,
    `2026-08-${String(20 - index).padStart(2, "0")}T09:00:00Z`,
    {
      threadKey: "renewal",
      subject: "Fleet renewal",
      body,
      direction: index % 2 === 0 ? "inbound" : "outbound",
      counterparts: "Dana Buyer",
    },
  ),
);

const rows: TimelineEntry[] = [
  ...thread.slice(0, 3),
  entry("withheld", "2026-08-17T12:00:00Z", {
    threadKey: "renewal",
    withheld: true,
  }),
  entry("call", "2026-08-17T10:30:00Z", {
    kind: "call",
    title: "Call about the delivery date",
    direction: "outbound",
    counterparts: "Dana Buyer",
    body: "Agreed to ship the first half in September.",
    provenance: { kind: "human", self: true },
  }),
  entry("task-late", "2026-08-16T08:00:00Z", {
    kind: "task",
    title: "Send the revised quote",
    isDone: false,
    overdue: true,
    terms: "Lena Fischer · Due 14 Aug 2026",
  }),
  entry("meeting", "2026-08-15T13:00:00Z", {
    kind: "meeting",
    title: "Quarterly review",
    counterparts: "Dana Buyer, Marc Dubois",
    provenance: { kind: "human", self: true },
  }),
  entry("note", "2026-08-14T16:00:00Z", {
    kind: "note",
    title: "",
    body: "Budget moves to the next quarter if the pilot slips.",
    provenance: { kind: "human", self: true },
  }),
  ...thread.slice(3),
].sort((newer, older) => stable(older.atIso, newer.atIso));

const oldest = rows[rows.length - 1];

const loading: PagedRead = {
  hasNextPage: true,
  isFetchingNextPage: true,
  isError: false,
  fetchNextPage: () => undefined,
};

function History({ end }: Readonly<{ end: boolean }>) {
  return (
    <StoryProviders>
      <Card style={{ maxWidth: 720 }}>
        <GroupedTimelineList zone={ZONE} groups={groupChronology(rows)} />
        {end && oldest ? (
          <HistoryStart oldest={oldest} />
        ) : (
          <ChronologyPager cut="all" last={oldest?.id ?? ""} query={loading} />
        )}
      </Card>
    </StoryProviders>
  );
}

// A list that crosses into the year before names that year on its days; the
// days of this year stand without one.
const thisYear = new Date().getFullYear();
const acrossTheYear: TimelineEntry[] = [
  entry("jan", `${thisYear}-01-02T10:00:00Z`, {
    kind: "call",
    title: "Call about the new year's volumes",
    counterparts: "Dana Buyer",
    provenance: { kind: "human", self: true },
  }),
  entry("dec", `${thisYear - 1}-12-30T15:00:00Z`, {
    kind: "note",
    title: "Year-end review",
    body: "Volumes held; the pilot moves to January.",
    provenance: { kind: "human", self: true },
  }),
];

function AcrossTheYear() {
  return (
    <StoryProviders>
      <Card style={{ maxWidth: 720 }}>
        <GroupedTimelineList
          zone={ZONE}
          groups={groupChronology(acrossTheYear)}
        />
      </Card>
    </StoryProviders>
  );
}

const meta: Meta<typeof History> = {
  title: "Records/Record 360/History pager",
  component: History,
};
export default meta;
type Story = StoryObj<typeof History>;

// The next page on its way: rows in the shape of the rows to come.
export const LoadingTheNextPage: Story = { args: { end: false } };

// Nothing older is left, so the list ends on the day its history starts.
export const StartOfHistory: Story = { args: { end: true } };

export const StartOfHistoryDark: Story = {
  ...StartOfHistory,
  globals: { theme: "dark" },
};

export const LoadingTheNextPageOnAPhone: Story = {
  ...LoadingTheNextPage,
  globals: { viewport: { value: "phone" } },
};

// The day heading stands in the time gutter; the year shows only off this year.
export const DaysAcrossTheYear: Story = { render: () => <AcrossTheYear /> };

// A phone's gutter holds the time alone, so the day stacks over its rows.
export const DaysAcrossTheYearOnAPhone: Story = {
  ...DaysAcrossTheYear,
  globals: { viewport: { value: "phone" } },
};
