// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactElement } from "react";
import { expect, waitFor, within } from "storybook/test";
import type { components } from "../api/schema";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { ViewerZoneProvider } from "../lib/viewerzone";
import { meeting } from "../testing/meetingfixture";
import { MeetingRhythm, type MeetingRhythmLabels } from "./meetingrhythm";

type Activity = components["schemas"]["Activity"];

const AS_OF = "2026-12-17T14:00:00Z";

const labels: MeetingRhythmLabels = {
  title: "Meeting rhythm",
  label: "Meetings with Alice Müller",
  meetings: "Meetings",
  meeting: "Meeting",
  noShow: "No-show",
  canceled: "Canceled",
  awaiting: "Outcome missing",
  held: (count) => `${count} held in the past year`,
  noShows: (count) => `${count} ${count === 1 ? "no-show" : "no-shows"}`,
  booked: "Booked",
  silence: (days) => `${days} days quiet`,
};

const at = (day: string, hour = "09:00") => `${day}T${hour}:00Z`;

let serial = 0;
const row = (
  day: string,
  subject: string,
  status: NonNullable<Activity["meeting_status"]> = "held",
  hour?: string,
) => {
  serial += 1;
  return meeting(`m-${serial}`, at(day, hour), subject, status);
};

// About twenty meetings over the year, with a long summer silence and four
// booked ahead. One is a no-show, one called off, one has no outcome logged.
const busyYear: Activity[] = [
  row("2026-01-08", "Kick-off"),
  row("2026-01-22", "Discovery workshop"),
  row("2026-02-05", "Weekly call"),
  row("2026-02-19", "Weekly call"),
  row("2026-03-05", "Pricing review", "no_show"),
  row("2026-03-12", "Pricing review"),
  row("2026-03-26", "Weekly call"),
  row("2026-04-09", "Weekly call"),
  row("2026-04-23", "Site visit, Hamburg plant 2"),
  row("2026-08-27", "Restart after the summer"),
  row("2026-09-10", "Weekly call"),
  row("2026-09-13", "Steering committee", "canceled"),
  row("2026-09-24", "Weekly call"),
  row("2026-10-14", "Lunch with Alice", "booked"),
  row("2026-11-05", "Weekly call"),
  row("2026-11-19", "Contract walkthrough"),
  row("2026-12-15", "Site visit, Hamburg plant 2"),
  row("2026-12-18", "Retrofit scope walkthrough", "booked", "10:00"),
  row("2026-12-23", "Pricing follow-up", "booked"),
  row("2027-01-07", "Weekly call", "booked"),
  row("2027-01-21", "Quarterly review", "booked"),
];

const meta: Meta<typeof MeetingRhythm> = {
  title: "Records/Record 360/Meeting rhythm",
  component: MeetingRhythm,
  args: { asOf: AS_OF, labels, meetings: busyYear },
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={UTC_ZONE}>
          <div style={{ maxWidth: "72rem" }}>
            <Story />
          </div>
        </ViewerZoneProvider>
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof MeetingRhythm>;

/** A year of meetings: the summer's silence named, four booked ahead. */
export const BusyYear: Story = {};

export const BusyYearDark: Story = { globals: { theme: "dark" } };

export const BusyYearPhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** The fewest meetings that draw a spine. */
export const ExactlyThree: Story = {
  args: {
    meetings: [
      row("2026-09-03", "Intro call"),
      row("2026-10-29", "Discovery call"),
      row("2026-12-08", "Proposal walkthrough"),
    ],
  },
};

/** Nothing booked: the silence since the last meeting runs to Today. */
export const AllPast: Story = {
  args: {
    meetings: [
      row("2026-05-06", "Intro call"),
      row("2026-06-03", "Discovery call"),
      row("2026-07-01", "Proposal walkthrough"),
      row("2026-07-15", "Negotiation"),
    ],
  },
};

/** A new record: every meeting still ahead, the next one from the read. */
export const AllAhead: Story = {
  args: {
    meetings: [
      row("2026-12-21", "Intro call", "booked"),
      row("2027-01-11", "Discovery call", "booked"),
    ],
    next: {
      activity_id: "next-1",
      starts_at: at("2026-12-18", "10:00"),
      occurred_precision: "instant",
      subject: "Retrofit scope walkthrough",
    },
  },
};

/** No-shows in amber and meetings called off hollow, each named on its chip. */
export const Missed: Story = {
  args: {
    meetings: [
      row("2026-08-04", "Intro call"),
      row("2026-09-01", "Discovery call", "no_show"),
      row("2026-09-15", "Discovery call"),
      row("2026-10-06", "Steering committee", "canceled"),
      row("2026-11-03", "Pricing review", "no_show"),
      row("2026-11-17", "Pricing review"),
    ],
  },
};

/** One meeting held this morning, one still to come this afternoon. */
export const MeetingToday: Story = {
  args: {
    meetings: [
      row("2026-10-20", "Intro call"),
      row("2026-11-24", "Discovery call"),
      row("2026-12-17", "Morning stand-up", "held", "08:00"),
      row("2026-12-17", "Pricing follow-up", "booked", "16:00"),
    ],
  },
};

/** Meetings older than a year open the spine on All time. */
export const OlderThanAYear: Story = {
  args: {
    meetings: [
      row("2025-02-11", "Kick-off"),
      row("2025-04-08", "Discovery call"),
      row("2025-09-16", "Proposal walkthrough"),
      row("2026-06-09", "Renewal call"),
      row("2026-11-24", "Quarterly review"),
      row("2027-01-12", "Planning", "booked"),
    ],
  },
};

const narrowPane = [
  (Story: () => ReactElement) => (
    <div style={{ inlineSize: "22rem" }}>
      <Story />
    </div>
  ),
];

/** A pane this narrow opens on a quarter, where chips still stand apart. */
export const NarrowPane: Story = {
  decorators: narrowPane,
  play: async ({ canvasElement }) => {
    // browser: layout, the zoom is chosen by the pane's measured width
    // The line keeps its default width until the first measurement lands.
    const quarter = await within(canvasElement).findByRole("button", {
      name: "Quarter",
    });
    await waitFor(() =>
      expect(quarter).toHaveAttribute("aria-pressed", "true"),
    );
  },
};

export const NarrowPaneDark: Story = {
  decorators: narrowPane,
  globals: { theme: "dark" },
};

// Seven booked meetings over a fortnight: each marker folds a few of them.
const bookedWeeks: Activity[] = [
  row("2026-09-10", "Weekly call"),
  row("2026-10-08", "Weekly call"),
  row("2026-11-12", "Weekly call"),
  ...[
    "2026-12-18",
    "2026-12-18",
    "2026-12-23",
    "2026-12-26",
    "2027-01-04",
    "2027-01-08",
    "2027-01-14",
  ].map((day, index) =>
    row(
      day,
      `Booked ${index + 1}`,
      "booked",
      `${String(9 + index).padStart(2, "0")}:00`,
    ),
  ),
];

/** Several booked meetings share a ring that counts them, keyed "Booked". */
export const BookedCluster: Story = { args: { meetings: bookedWeeks } };

export const BookedClusterDark: Story = {
  args: { meetings: bookedWeeks },
  globals: { theme: "dark" },
};

/** With no no-show, the head counts only what was held. */
export const NoNoShows: Story = {
  args: {
    meetings: busyYear.filter((meet) => meet.meeting_status !== "no_show"),
  },
};

/** A withheld read draws nothing. */
export const Withheld: Story = { args: { withheld: true } };
