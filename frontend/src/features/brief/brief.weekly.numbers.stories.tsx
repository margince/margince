// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en } from "../../i18n/en";
import { wholeWeek } from "../../testing/brief.fixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { weeklyNumericStatus } from "./brief.numeric";
import { YourNumbers } from "./brief.weekly.numbers";
import "./brief.css";
import "./brief.weekly.css";

// The week's figures as one column: the four it is judged by, then the
// breakdown and how it was counted, each behind its own opener.
const meta = {
  title: "Shell/Home/Weekly numbers",
  component: YourNumbers,
  beforeEach: () => {
    installFetchStub({});
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: {
    review: wholeWeek,
    numeric: weeklyNumericStatus(
      wholeWeek.numeric_summary,
      wholeWeek.leads_withheld,
    ),
  },
} satisfies Meta<typeof YourNumbers>;
export default meta;

type Story = StoryObj<typeof meta>;

export const WholeWeek: Story = {
  play: async ({ canvasElement }) => {
    // state: the figures head their column, with the breakdown still closed
    const column = within(canvasElement);
    await expect(
      column.getByRole("heading", { name: en["brief.weekly.numbers"] }),
    ).toBeVisible();
    await expect(column.getByText(en["brief.report.breakdown"])).toBeVisible();
  },
};
