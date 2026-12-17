// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Card } from "../../design-system/atoms";
import { browserZone } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import { TimelineDays } from "./scheduledsends.days";
import { dayGroups } from "./scheduledtimeline";
import "./scheduledsends.css";

// The rail of days: a heading per calendar day, its rows on one line down the start edge.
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

function Days({ sends }: Readonly<{ sends: ScheduledSend[] }>) {
  return (
    <StoryProviders>
      <TimelineDays
        days={dayGroups(sends, zone)}
        now={now}
        zone={zone}
        renderRow={(row) => (
          <Card as="li" key={row.id} className="scheduledsends-send">
            {row.subject}
          </Card>
        )}
      />
    </StoryProviders>
  );
}

/** Today and tomorrow in words, a later day by its date. */
export const ThreeDays: Story = {
  render: () => (
    <Days
      sends={[send(1, 0, 23), send(2, 1, 9), send(3, 1, 14), send(4, 5, 9)]}
    />
  ),
};
