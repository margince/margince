// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import {
  StandingTimeline,
  type TimelineEvent,
  type TimelineMark,
} from "./standingtimeline";

const meta = {
  title: "Components/Text and data display/Standing timeline axis",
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
} satisfies Meta<typeof StandingTimeline>;
export default meta;

type Story = StoryObj<typeof meta>;

const AS_OF = "2026-12-09T09:00:00Z";

const sent = (key: string, at: string, when: string): TimelineMark => ({
  key,
  at,
  precision: "instant",
  kind: "email",
  side: "ours",
  what: "Email",
  title: "Following up",
  detail: "Sent to Dana Reyes",
  when,
});

/** Two weeks since the last exchange: a hairline in the silence's tone where
 *  it began, its length in words reading on from it on a short tick. */
export const Silence: Story = {
  args: {
    label: "Katrin over time",
    asOf: AS_OF,
    record: UTC_ZONE,
    events: [],
    marks: [sent("1", "2026-11-25T10:00:00Z", "25 Nov")],
    gap: {
      from: "2026-11-25T10:00:00Z",
      title: "14 days",
      sub: "since last contact",
      tone: "danger",
    },
  },
  play: async ({ canvasElement }) => {
    const line = canvasElement.querySelector(".standing-timeline-gap");
    await expect(line).not.toBeNull();
    await expect(
      canvasElement.querySelector(
        '.standing-timeline-stop-tick[data-tone="gap"]',
      ),
    ).not.toBeNull();
  },
};

/** Seven months of silence: its words read on from its hairline over the
 *  quiet months, and the one exchange before it stands at the same day. */
export const LongSilence: Story = {
  args: {
    label: "Lim over time",
    asOf: AS_OF,
    record: UTC_ZONE,
    events: [],
    marks: [sent("1", "2026-05-08T10:00:00Z", "8 May")],
    gap: {
      from: "2026-05-08T10:00:00Z",
      title: "215 days",
      sub: "since last contact",
      tone: "danger",
    },
  },
};

const late: TimelineEvent = {
  key: "late",
  at: "2026-12-05",
  title: "Send the cut-over plan",
  sub: "Due 5 Dec · Tran Quoc Bao",
  kind: "late",
  noun: "Task due",
};
const meeting: TimelineEvent = {
  key: "meeting",
  at: "2026-12-10T03:00:00Z",
  title: "Cut-over rehearsal",
  sub: "10 Dec, 03:00 · Nguyen Hoang Minh",
  kind: "ahead",
  noun: "Meeting",
};
const close: TimelineEvent = {
  key: "close",
  at: "2027-01-15",
  title: "Expected close",
  sub: "15 Jan",
  kind: "end",
};

/** An overdue task, a meeting tomorrow and a close ahead, all near Today. The
 *  overdue stop stands beside the red hairline that opens its stretch, the
 *  others on leaders to their points, the one with no room is left to its
 *  marker's card, and the meeting on Today's day takes the axis there while
 *  Today's hairline still marks it. */
export const CrowdedNearToday: Story = {
  args: {
    label: "FPT IS over time",
    asOf: AS_OF,
    record: UTC_ZONE,
    events: [late, meeting, close],
    marks: [
      sent("1", "2026-11-17T10:00:00Z", "17 Nov"),
      { ...sent("2", "2026-12-04T10:00:00Z", "4 Dec"), side: "theirs" },
    ],
  },
  play: async ({ canvasElement }) => {
    const leaders = canvasElement.querySelectorAll(".standing-timeline-leader");
    const ticks = canvasElement.querySelectorAll(
      ".standing-timeline-stop-tick",
    );
    const labels = canvasElement.querySelectorAll(
      ".standing-timeline-stop-label",
    );
    await expect(leaders.length + ticks.length).toBe(labels.length);
  },
};

/** An overdue stretch inside a silence: two hairlines, the silence's and the
 *  overdue's, each with its words beside it on the shared top row, and the
 *  spine red from the due day to Today. */
export const OverdueInSilence: Story = {
  args: {
    label: "Vinatech over time",
    asOf: AS_OF,
    record: UTC_ZONE,
    events: [late],
    marks: [sent("1", "2026-12-02T10:00:00Z", "2 Dec")],
    gap: {
      from: "2026-12-02T10:00:00Z",
      title: "7 days",
      sub: "waiting on them",
    },
  },
};

/** Nothing has happened yet, only a close ahead: no lanes and no key, the
 *  line from Today to the close with the close named on its leader. */
export const OnlyAhead: Story = {
  args: {
    label: "Xentral over time",
    asOf: AS_OF,
    record: UTC_ZONE,
    events: [close],
  },
};

/** A silence older than the range: Month shows no day it began, so there is
 *  no hairline, and its words name it at the start of the line. */
export const SilenceBeforeRange: Story = {
  args: {
    label: "Wiegert over time",
    asOf: AS_OF,
    record: UTC_ZONE,
    events: [],
    marks: [sent("1", "2026-09-05T10:00:00Z", "5 Sept")],
    gap: {
      from: "2026-09-05T10:00:00Z",
      title: "95 days",
      sub: "since last contact",
      tone: "danger",
    },
  },
  play: async ({ canvasElement }) => {
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Month" }),
    );
    await expect(
      canvasElement.querySelector(".standing-timeline-gap"),
    ).toBeNull();
    await expect(
      canvasElement.querySelector(
        '.standing-timeline-stop-label[data-tone="gap"]',
      ),
    ).not.toBeNull();
  },
};
