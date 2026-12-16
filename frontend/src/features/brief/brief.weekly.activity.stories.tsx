// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { WeekActivity } from "./brief.weekly.activity";

// The weekly report's activity columns. The line under them names the busiest
// day, a sentence Margince wrote, so it reads in its voice.

const quiet = { emails_sent: 0, calls_logged: 0, meetings_held: 0 };

const WEEK = [
  { day: "2026-06-01", ...quiet, emails_sent: 4 },
  { day: "2026-06-02", emails_sent: 6, calls_logged: 2, meetings_held: 1 },
  { day: "2026-06-03", ...quiet },
  { day: "2026-06-04", ...quiet, calls_logged: 1 },
  { day: "2026-06-05", ...quiet, emails_sent: 2 },
];

const meta: Meta = {
  title: "Shell/Home/Weekly activity",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const Week: Story = {
  render: () => (
    <StoryProviders>
      <WeekActivity days={WEEK} />
    </StoryProviders>
  ),
};
