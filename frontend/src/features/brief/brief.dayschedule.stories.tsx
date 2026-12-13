// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Heading } from "../../design-system/heading";
import type { Worklist } from "../../lib/worklisttypes";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { DaySchedule, SoonMeetingCue } from "./brief.dayschedule";
import { HorizonCard } from "./brief.horizon";

// A fixed local afternoon, so the line and its now pill draw the same every run.
const at = (hour: number, minute = 0) =>
  new Date(2026, 8, 13, hour, minute).getTime();
const meeting = (
  id: string,
  hour: number,
  minute: number,
  title: string,
  prepared = true,
) => ({
  ...meetingRow(id, prepared, new Date(at(hour, minute)).toISOString()),
  title,
});

const crowded: Worklist = readingsDay({}, [
  meeting("m-1", 8, 0, "Nordwind Logistik: Kick-off Lagerverwaltung"),
  meeting("m-2", 9, 30, "Helio pricing call", false),
  meeting("m-3", 11, 0, "Beckhoff Integrationsworkshop Phase 2"),
  meeting("m-4", 13, 15, "Quarterly business review with Xentral", false),
  meeting("m-5", 13, 30, "Sơn Thịnh Phát — họp triển khai giai đoạn 3", false),
  meeting("m-6", 15, 0, "Contract walk-through"),
  meeting("m-7", 16, 30, "Brevo campaign data sync", false),
  meeting("m-8", 17, 30, "Internal forecast call"),
]);

const meta: Meta = {
  title: "Shell/Home/Meetings foot",
  decorators: [
    (Story) => (
      <div style={{ padding: "var(--space-6)" }}>
        <StoryProviders>
          <Story />
        </StoryProviders>
      </div>
    ),
  ],
};
export default meta;
type Story = StoryObj;

// A full afternoon on a desktop card. Past meetings give up their names first;
// the rest keep theirs in three rows, and what is left folds into "+N more".
export const Crowded: Story = {
  render: () => (
    <div style={{ inlineSize: "60rem" }}>
      <DaySchedule day={crowded} state="ready" now={at(13)} />
    </div>
  ),
};

export const CrowdedDark: Story = {
  globals: { theme: "dark" },
  render: Crowded.render,
};

// A phone-wide card lists the meetings in the line's place, and names the one
// about to start under the greeting.
export const NarrowCard: Story = {
  render: () => (
    <div style={{ inlineSize: "24rem" }}>
      <HorizonCard
        day={crowded}
        head={
          <>
            <Heading size="xlarge">Good afternoon, Mira</Heading>
            <SoonMeetingCue day={crowded} now={at(13)} />
          </>
        }
        focus={<p>The lead task stands here.</p>}
        foot={<DaySchedule day={crowded} state="ready" now={at(13)} />}
      />
    </div>
  ),
};
