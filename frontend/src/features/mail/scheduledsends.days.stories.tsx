// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { PanelRow } from "../../design-system/panel";
import { browserZone } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import { GhostDay, TimelineDays } from "./scheduledsends.days";
import { timelineGroups } from "./scheduledtimeline";
import "./scheduledsends.css";

// The rail of days: a heading per calendar day over one surface, its rows on a line down the gutter.
const meta: Meta = {
  title: "Patterns/Scheduled queue days",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const zone = browserZone();
const now = new Date();

function inDays(days: number, hour: number): string {
  const at = new Date(now);
  at.setDate(at.getDate() + days);
  at.setHours(hour, 0, 0, 0);
  return at.toISOString();
}

const send = (n: number, days: number, hour: number): ScheduledSend => ({
  id: `019f7e65-fbf7-7114-b114-${String(n).padStart(12, "0")}`,
  status: "scheduled",
  scheduled_at: inDays(days, hour),
  scheduled_tz: zone,
  subject: `Follow-up ${n}`,
  to: ["ceo@acme.example"],
  version: 1,
  created_at: inDays(-3, 9),
  updated_at: inDays(-3, 9),
});

function Days({
  sends,
  by = "day",
}: Readonly<{ sends: ScheduledSend[]; by?: "day" | "week" }>) {
  return (
    <StoryProviders>
      <TimelineDays
        days={timelineGroups(
          sends,
          zone,
          by === "week" ? "history" : "upcoming",
          1,
        )}
        by={by}
        now={now}
        zone={zone}
        renderRow={(row) => (
          <li key={row.id}>
            <PanelRow record className="scheduledsends-send">
              <span className="scheduledsends-rail" aria-hidden="true" />
              <span className="scheduledsends-head">{row.subject}</span>
            </PanelRow>
          </li>
        )}
      />
    </StoryProviders>
  );
}

export const Loading: Story = {
  render: () => (
    <StoryProviders>
      <GhostDay />
    </StoryProviders>
  ),
};

/** Today and tomorrow in words, a later day by its date. */
export const ThreeDays: Story = {
  render: () => (
    <Days
      sends={[send(1, 0, 23), send(2, 1, 9), send(3, 1, 14), send(4, 5, 9)]}
    />
  ),
};

/** History's grouping: this week and last in words, an older week by its first day. */
export const Weeks: Story = {
  render: () => (
    <Days
      by="week"
      sends={[
        send(1, -1, 9),
        send(2, -8, 14),
        send(3, -9, 10),
        send(4, -30, 9),
      ].map((row) => ({ ...row, status: "sent", sent_at: row.scheduled_at }))}
    />
  ),
};
