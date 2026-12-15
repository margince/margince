// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import {
  StandingTimeline,
  type WeekDay,
  type WeekLineProps,
} from "./standingtimeline";

const meta = {
  title: "Components/Text and data display/Standing timeline week",
  component: StandingTimeline,
  args: {
    scale: "week",
    label: "Last week",
    empty: "Nothing logged last week.",
    days: [],
  },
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
} satisfies Meta<WeekLineProps>;
export default meta;

type Story = StoryObj<typeof meta>;

// Monday 7 to Sunday 13 December 2026.
const week = (over: Record<number, Partial<WeekDay>> = {}): WeekDay[] =>
  Array.from({ length: 7 }, (_, index) => ({
    day: `2026-12-${String(7 + index).padStart(2, "0")}`,
    emails: 0,
    calls: 0,
    meetings: 0,
    outcomes: [],
    ...over[index],
  }));

/** A busy week: a win, a loss and a deal moved on above the axis, the
 *  team's emails, calls and meetings as the wave below. */
export const Busy: Story = {
  args: {
    days: week({
      0: { emails: 9, calls: 3, meetings: 1 },
      1: {
        emails: 6,
        calls: 2,
        meetings: 1,
        outcomes: [
          { key: "w", result: "won", title: "Airwallex", amount: "€185,000" },
        ],
      },
      2: { emails: 4, calls: 5, meetings: 2 },
      3: {
        emails: 7,
        calls: 1,
        outcomes: [
          {
            key: "l",
            result: "lost",
            title: "Halden Group",
            amount: "€42,000",
          },
          { key: "m", result: "moved", title: "Nordlicht", amount: "€64,000" },
        ],
      },
      4: { emails: 3, calls: 2, meetings: 3 },
      6: { emails: 2 },
    }),
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the key names both halves over the drawn week
    const canvas = within(canvasElement);
    const line = canvas.getByRole("group", { name: "Last week" });
    await expect(line).toHaveTextContent(englishCopy["standing.week.outcomes"]);
    await expect(line).toHaveTextContent(englishCopy["standing.week.work"]);
    await expect(
      canvas.getByRole("button", {
        name: "Tue · 6 emails, 2 calls, 1 meeting · Won Airwallex €185,000",
      }),
    ).toBeVisible();
  },
};

/** A quiet week: a little work, nothing decided, an empty weekend kept
 *  narrow. */
export const Quiet: Story = {
  args: {
    days: week({
      0: { emails: 2 },
      2: { calls: 1 },
      3: { emails: 1, meetings: 1 },
    }),
  },
};

/** Nothing logged: one line in place of the plot. */
export const Empty: Story = {
  args: { days: week() },
};
