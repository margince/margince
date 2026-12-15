// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import {
  type RecordLineProps,
  StandingTimeline,
  type TimelineMark,
} from "./standingtimeline";

const meta = {
  title: "Components/Text and data display/Standing timeline marks",
  component: StandingTimeline,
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
} satisfies Meta<RecordLineProps>;
export default meta;

type Story = StoryObj<typeof meta>;

const mail = (
  key: string,
  at: string,
  when: string,
  side: TimelineMark["side"],
): TimelineMark => ({
  key,
  at,
  precision: "instant",
  kind: "email",
  side,
  what: "Email",
  title: "Re: walkthrough",
  detail: side === "theirs" ? "From Dana Reyes" : undefined,
  when,
});

/** A lone mail and a pair a day apart. Each chip's name carries its day, so
 *  neither reads as a second "Email" beside the record's own action. */
export const NamedByDay: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [
      {
        key: "k",
        at: "2026-06-03",
        precision: "day",
        title: "Kickoff call",
        kind: "done",
      },
      {
        key: "c",
        at: "2026-09-30",
        precision: "day",
        title: "Expected close",
        kind: "end",
      },
    ],
    marks: [
      mail("1", "2026-06-10T09:00:00Z", "10 Jun", "theirs"),
      mail("2", "2026-08-11T09:00:00Z", "11 Aug", "theirs"),
      mail("3", "2026-08-12T09:00:00Z", "12 Aug", "ours"),
    ],
  },
};

const logged = (
  key: string,
  at: string,
  when: string,
  kind: "meeting" | "note",
): TimelineMark => ({
  key,
  at,
  precision: "instant",
  kind,
  what: kind === "meeting" ? "Meeting" : "Note",
  title: kind === "meeting" ? "Site walkthrough" : "Call notes",
  when,
});

/** All three lanes: what came in above, what went out below, and a meeting
 *  and a note on the axis. The note on the task's due day steps aside, since
 *  the task's marker keeps its day. */
export const ThreeLanes: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [
      {
        key: "t",
        at: "2026-07-20",
        precision: "day",
        title: "Send the offer",
        kind: "done",
      },
      {
        key: "c",
        at: "2026-09-30",
        precision: "day",
        title: "Expected close",
        kind: "end",
      },
    ],
    marks: [
      mail("1", "2026-06-10T09:00:00Z", "10 Jun", "theirs"),
      mail("2", "2026-06-18T09:00:00Z", "18 Jun", "ours"),
      logged("3", "2026-07-02T09:00:00Z", "2 Jul", "meeting"),
      logged("4", "2026-07-20T09:00:00Z", "20 Jul", "note"),
      mail("5", "2026-08-11T09:00:00Z", "11 Aug", "theirs"),
    ],
  },
};

/** Only one side has written: the key names only that lane. */
export const OneSideOnly: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [],
    marks: [
      mail("1", "2026-07-10T09:00:00Z", "10 Jul", "theirs"),
      mail("2", "2026-08-01T09:00:00Z", "1 Aug", "theirs"),
    ],
  },
};

/** One item on the whole line. */
export const OneItem: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [],
    marks: [mail("1", "2026-08-05T09:00:00Z", "5 Aug", "ours")],
  },
};

// A busy quarter: a mail most days from either side, a note every week.
const busy = Array.from({ length: 72 }, (_, index): TimelineMark => {
  const day = new Date(Date.UTC(2026, 4, 20 + Math.floor(index * 1.15)));
  const when = `${day.getUTCDate()} ${["May", "Jun", "Jul", "Aug"][day.getUTCMonth() - 4]}`;
  return index % 6 === 5
    ? logged(String(index), day.toISOString(), when, "note")
    : mail(
        String(index),
        day.toISOString(),
        when,
        index % 3 ? "theirs" : "ours",
      );
});

/** Seventy-two items in a quarter: each lane folds near chips into one that
 *  counts them, and no two chips touch. */
export const DenseQuarter: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [
      {
        key: "c",
        at: "2026-09-30",
        precision: "day",
        title: "Expected close",
        kind: "end",
      },
    ],
    marks: busy,
  },
};

/** A decided record whose rows are older than a month: on Month the line
 *  says nothing is dated in that range rather than drawing a bare axis. An
 *  open one names its silence there instead (`SilenceBeforeRange`). */
export const EmptyRange: Story = {
  args: {
    label: "Brandt Automotive over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [
      {
        key: "w",
        at: "2026-04-03",
        precision: "day",
        title: "Won",
        kind: "end",
        outcome: "won",
      },
    ],
    marks: [mail("1", "2026-04-02T09:00:00Z", "2 Apr", "theirs")],
  },
  play: async ({ canvasElement }) => {
    // state: the Month zoom, which no prop opens the line at
    const month = within(canvasElement).getByRole("button", { name: "Month" });
    await userEvent.click(month);
    await expect(
      await within(canvasElement).findByText(
        englishCopy["standing.timeline.emptyRange"],
      ),
    ).toBeVisible();
  },
};

/** A won record: its flag, the mail before it, and no silence, since nobody
 *  waits on a decided deal. */
export const Closed: Story = {
  args: {
    label: "Ratepay first contract over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [
      {
        key: "w",
        at: "2026-07-02",
        precision: "day",
        title: "Won",
        kind: "end",
        outcome: "won",
      },
    ],
    marks: [
      mail("1", "2026-05-10T09:00:00Z", "10 May", "theirs"),
      mail("2", "2026-06-28T09:00:00Z", "28 Jun", "ours"),
    ],
  },
};

/** The close's card names the deals that close that day, each a door, with
 *  how far ahead the day is in its head. */
export const CloseWithDeals: Story = {
  args: {
    label: "FPT IS over time",
    asOf: "2026-08-13T09:00:00Z",
    record: UTC_ZONE,
    events: [
      {
        key: "close",
        at: "2026-09-30",
        precision: "day",
        title: englishCopy["deals.close"],
        sub: "30 Sept",
        kind: "end",
        rows: [
          {
            key: "d1",
            title: "Warehouse two rollout",
            sub: "Negotiation",
            right: "€88k",
            href: "#/deals/d1",
          },
        ],
      },
    ],
    marks: [mail("1", "2026-08-05T09:00:00Z", "5 Aug", "theirs")],
  },
  play: async ({ canvasElement }) => {
    // state: the close's card open, which only a press opens
    const marker = within(canvasElement).getByRole("button", {
      name: new RegExp(englishCopy["deals.close"]),
    });
    await userEvent.click(marker);
    await expect(
      await within(document.body).findByText(/in 48 days/),
    ).toBeVisible();
  },
};
