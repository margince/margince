// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import {
  StandingTimeline,
  StandingTimelinePanel,
  type TimelineEvent,
  type TimelineMark,
} from "./standingtimeline";

const meta: Meta<typeof StandingTimeline> = {
  title: "Components/Text and data display/Standing timeline",
  component: StandingTimeline,
  args: { record: UTC_ZONE },
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "52rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof StandingTimeline>;

const company: TimelineEvent[] = [
  {
    key: "k",
    at: "2026-06-03",
    precision: "day",
    title: "Kickoff call",
    sub: "3 Jun · meeting",
    kind: "done",
  },
  {
    key: "p",
    at: "2026-06-18",
    precision: "day",
    title: "Proposal sent",
    sub: "18 Jun · Fleet retrofit",
    kind: "done",
  },
  {
    key: "s",
    at: "2026-07-20",
    precision: "day",
    title: "Site visit",
    sub: "20 Jul · notes",
    kind: "done",
  },
  {
    key: "r",
    at: "2026-07-25",
    precision: "day",
    title: "Renewal paperwork",
    sub: "due 25 Jul · late",
    kind: "late",
  },
  {
    key: "d",
    at: "2026-08-01",
    precision: "day",
    title: "Dana wrote",
    sub: "1 Aug · last contact",
    kind: "last",
  },
  {
    key: "w",
    at: "2026-08-20",
    precision: "day",
    title: "Walkthrough",
    sub: "20 Aug · booked",
    kind: "ahead",
  },
  {
    key: "c",
    at: "2026-09-30",
    precision: "day",
    title: "Expected close",
    sub: "30 Sep · €48,000",
    kind: "end",
  },
];

/** Four months of an account: month lines, twelve quiet days, today. */
export const Months: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    events: company,
    gap: { from: "2026-08-01", title: "12 days", sub: "no reply" },
  },
};

/** A lead a fortnight old: the axis counts weeks. */
export const Weeks: Story = {
  args: {
    label: "Jonas Weber over time",
    asOf: "2026-08-13T09:00:00Z",
    gap: { from: "2026-08-09", title: "4 days", sub: "your move" },
    events: [
      {
        key: "f",
        at: "2026-08-02",
        precision: "day",
        title: "Web form",
        sub: "2 Aug · fleet tracking",
        kind: "done",
      },
      {
        key: "r",
        at: "2026-08-04",
        precision: "day",
        title: "We replied",
        sub: "4 Aug · in 2 h",
        kind: "done",
      },
      {
        key: "j",
        at: "2026-08-09",
        precision: "day",
        title: "Jonas replied",
        sub: "9 Aug · last contact",
        kind: "last",
      },
      {
        key: "d",
        at: "2026-08-15",
        precision: "day",
        title: "Demo",
        sub: "15 Aug · booked",
        kind: "ahead",
      },
    ],
  },
};

/** Nine months of a project, with its target end at the axis's last day. */
export const LongProject: Story = {
  args: {
    label: "Depot rollout over time",
    asOf: "2026-08-13T09:00:00Z",
    gap: { from: "2026-08-06", title: "7 days", sub: "no update" },
    events: [
      {
        key: "o",
        at: "2026-03-01",
        precision: "day",
        title: "Initiative opened",
        sub: "1 Mar · by Lena",
        kind: "done",
      },
      {
        key: "c",
        at: "2026-04-01",
        precision: "day",
        title: "Contract signed",
        sub: "1 Apr · now delivering",
        kind: "done",
      },
      {
        key: "w",
        at: "2026-06-02",
        precision: "day",
        title: "Phase one won",
        sub: "2 Jun · €4,500",
        kind: "done",
      },
      {
        key: "a",
        at: "2026-07-03",
        precision: "day",
        title: "Kickoff agenda",
        sub: "due 3 Jul · late",
        kind: "late",
      },
      {
        key: "s",
        at: "2026-08-06",
        precision: "day",
        title: "Site report",
        sub: "6 Aug · last update",
        kind: "last",
      },
      {
        key: "e",
        at: "2026-11-30",
        precision: "day",
        title: "Target end",
        sub: "30 Nov",
        kind: "end",
      },
    ],
  },
};

/** Six years from a target end to today: one grid line per year, named by it. */
export const SeveralYears: Story = {
  args: {
    label: "Brandt rollout over time",
    asOf: "2026-11-16T09:00:00Z",
    events: [
      {
        key: "e",
        at: "2020-11-15",
        precision: "day",
        title: "Target end",
        sub: "15 Nov 2020",
        kind: "end",
      },
      {
        key: "o",
        at: "2026-11-16",
        precision: "day",
        title: "Opened",
        sub: "16 Nov · by Lena",
        kind: "done",
      },
    ],
  },
};

/** A month axis across New Year: the first line and January name the year. */
export const AcrossNewYear: Story = {
  args: {
    label: "Brandt rollout over time",
    asOf: "2027-02-10T09:00:00Z",
    events: [
      {
        key: "k",
        at: "2026-10-03",
        precision: "day",
        title: "Kickoff",
        sub: "3 Oct 2026",
        kind: "done",
      },
      {
        key: "r",
        at: "2027-02-10",
        precision: "day",
        title: "Review",
        sub: "10 Feb · last update",
        kind: "last",
      },
    ],
  },
};

/** Five events in one week: they share one marker that lists them all,
 *  and the line names only the stop a reader needs, never one word on
 *  another. */
export const Crowded: Story = {
  args: {
    label: "A busy week over time",
    asOf: "2026-08-13T09:00:00Z",
    events: [
      "Retrofit proposal",
      "Expansion workshop",
      "Following up on capacity",
      "Revised offer",
      "ROI discussion",
    ].map(
      (title, index): TimelineEvent => ({
        key: `busy-${index}`,
        at: `2026-08-0${index + 3}`,
        precision: "day",
        title,
        sub: `${index + 3} Aug · email`,
        kind: index === 4 ? "last" : "done",
      }),
    ),
  },
  play: async ({ canvasElement }) => {
    // browser: layout, no two stop labels overlap
    const boxes = [
      ...canvasElement.querySelectorAll(".standing-timeline-stop-label"),
    ].map((label) => label.getBoundingClientRect());
    const clashes = boxes.filter((box, index) =>
      boxes
        .slice(index + 1)
        .some((other) => box.left < other.right && other.left < box.right),
    );
    await expect(clashes).toHaveLength(0);
  },
};

/** A deal through its stages: the past spine cut where each stage began,
 *  the one it stands in in the accent and named with its start on the
 *  foot, the silence as a wash behind the lanes, and the close named by
 *  what it is. */
export const Staged: Story = {
  args: {
    label: "Fleet retrofit over time",
    asOf: "2026-08-13T09:00:00Z",
    events: [
      {
        key: "close",
        at: "2026-09-04",
        precision: "day",
        title: "Expected close",
        noun: "Close",
        kind: "end",
      },
    ],
    stretches: [
      { key: "qualify", from: "2026-05-20T09:00:00Z", name: "Qualify" },
      { key: "proposal", from: "2026-06-18T09:00:00Z", name: "Proposal" },
      {
        key: "negotiation",
        from: "2026-07-22T09:00:00Z",
        name: "Negotiation",
      },
    ],
    gap: { from: "2026-07-28", title: "16 days", sub: "since they last wrote" },
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the current stage is named with the day it began
    const names = [
      ...canvasElement.querySelectorAll(".standing-timeline-stretch-name"),
    ].map((name) => name.textContent);
    await expect(names).toContain("Negotiation since 22 Jul");
  },
};

/** A record with nothing dated: one quiet sentence over a bare axis, with
 *  Today on it. */
export const NothingDated: Story = {
  args: {
    label: "A new record over time",
    asOf: "2026-08-13T09:00:00Z",
    events: [],
  },
};

const mark = (
  key: string,
  at: string,
  when: string,
  kind: TimelineMark["kind"],
  title: string,
  side?: TimelineMark["side"],
): TimelineMark => ({
  key,
  at,
  precision: "instant",
  kind,
  side,
  what: kind === "email" ? "Email" : kind === "call" ? "Call" : "Note",
  title,
  detail: side === "theirs" ? "From Dana Reyes" : undefined,
  when,
});

/** Logged mail and calls as chips above the line. Two a day apart share one
 *  chip with a count, and the ones near Today are held back from its pill. */
export const WithMarks: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    events: company,
    marks: [
      mark("1", "2026-06-10", "10 Jun", "email", "Scope question", "theirs"),
      mark("2", "2026-06-24", "24 Jun", "call", "Pricing call", "ours"),
      mark("3", "2026-07-08", "8 Jul", "note", "Site visit notes"),
      mark("4", "2026-07-09", "9 Jul", "email", "Revised offer", "ours"),
      mark("5", "2026-08-11", "11 Aug", "email", "Re: walkthrough", "theirs"),
      mark("6", "2026-08-12", "12 Aug", "email", "Re: walkthrough", "ours"),
    ],
  },
};

const meetingMark = (
  key: string,
  at: string,
  when: string,
  state?: TimelineMark["state"],
): TimelineMark => ({
  key,
  at,
  precision: "instant",
  kind: "meeting",
  what: "Meeting",
  title: "Weekly call",
  when,
  state,
});

/** One kind of mark: the key names the axis "Meetings" and each state's
 *  tone, a no-show amber and one called off hollow. The longest silence ended
 *  at a later meeting, so its words stand between its two days. */
export const MeetingsOnly: Story = {
  args: {
    label: "Meetings with Dana Reyes",
    asOf: "2026-08-13T09:00:00Z",
    axisName: "Meetings",
    events: [
      {
        key: "n",
        at: "2026-08-20T09:00:00Z",
        precision: "instant",
        title: "Walkthrough",
        sub: "20 Aug",
        kind: "ahead",
      },
    ],
    gap: {
      from: "2026-03-18T09:00:00Z",
      to: "2026-06-03T09:00:00Z",
      title: "77 days quiet",
      sub: "18 Mar to 3 Jun",
    },
    marks: [
      meetingMark("1", "2026-02-18T09:00:00Z", "18 Feb"),
      meetingMark("2", "2026-03-04T09:00:00Z", "4 Mar", {
        word: "No-show",
        tone: "warning",
      }),
      meetingMark("3", "2026-03-18T09:00:00Z", "18 Mar"),
      meetingMark("4", "2026-06-03T09:00:00Z", "3 Jun"),
      meetingMark("5", "2026-06-24T09:00:00Z", "24 Jun", {
        word: "Canceled",
        tone: "muted",
      }),
      meetingMark("6", "2026-07-08T09:00:00Z", "8 Jul"),
      meetingMark("7", "2026-07-29T09:00:00Z", "29 Jul"),
    ],
  },
};

export const MeetingsOnlyDark: Story = {
  ...MeetingsOnly,
  globals: { theme: "dark" },
};

/** The rows are still being read: the line holds its place with its bones,
 *  and builds once they land. */
export const Pending: Story = {
  args: {
    ...WithMarks.args,
    history: {
      activities: [],
      hasNextPage: false,
      isFetchingNextPage: false,
      fetchNextPage: () => undefined,
      isError: false,
      isPending: true,
    },
  },
};

/** Only logged items, the oldest from before the last quarter: the line opens
 *  wide enough to show it. */
export const OnlyOldMarks: Story = {
  args: {
    label: "Dana Reyes over time",
    asOf: "2026-08-13T09:00:00Z",
    events: [],
    marks: [
      mark("1", "2026-01-12", "12 Jan", "email", "Intro", "theirs"),
      mark("2", "2026-07-20", "20 Jul", "call", "Catch-up call", "ours"),
    ],
  },
};

/** The same account with its close years out: the close sits past a break
 *  that names its month and year, so the recent months keep their room. */
export const FarClose: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    events: company.map((event) =>
      event.key === "c"
        ? { ...event, at: "2029-08-29", sub: "29 Aug · €48,000" }
        : event,
    ),
  },
};

// The account's deal decided on 5 Aug, before the day it was read: the close
// carries its outcome and stands as a flag.
const decided = (outcome: "won" | "lost", title: string): TimelineEvent[] => [
  ...company.filter((event) => !["w", "c"].includes(event.key)),
  {
    key: "c",
    at: "2026-08-05T15:00:00Z",
    precision: "instant",
    title,
    sub: "5 Aug",
    kind: "end",
    outcome,
  },
];

/** A won deal: a green flag on the day it was won. */
export const Won: Story = {
  args: {
    label: "Fleet retrofit over time",
    asOf: "2026-08-13T09:00:00Z",
    events: decided("won", "Won"),
    marks: [
      mark("1", "2026-07-08", "8 Jul", "email", "Revised offer", "ours"),
      mark("2", "2026-08-04", "4 Aug", "email", "Signed order", "theirs"),
    ],
  },
};

/** A lost deal: the same flag in grey, so a loss reads calmly. */
export const Lost: Story = {
  args: {
    label: "Fleet retrofit over time",
    asOf: "2026-08-13T09:00:00Z",
    events: decided("lost", "Lost"),
  },
};

/** At the head of a record's History tab: one titled pane over the line. */
export const AsHistoryPanel: Story = {
  args: Months.args,
  render: (args) => <StandingTimelinePanel {...args} />,
};

/** Nothing dated on the record: the History tab draws no empty pane. */
export const AsHistoryPanelEmpty: Story = {
  args: { ...Months.args, events: [], marks: [], gap: undefined },
  render: (args) => <StandingTimelinePanel {...args} />,
};
