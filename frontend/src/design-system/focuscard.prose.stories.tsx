// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { ReadingsProse } from "./focuscard.prose";

// A record's readings as one paragraph, as the lead story on Home prints them:
// a reading's own sentence where it has one, else "label: value".
const meta = {
  title: "Components/Layout and structure/Readings prose",
  component: ReadingsProse,
  args: {
    signals: [
      {
        key: "reply",
        label: "Last reply",
        value: "2 days ago",
        sentence: "The buyer last wrote 2 days ago.",
      },
      {
        key: "stage",
        label: "Stage",
        value: "Proposal",
        detail: "since 2 Dec",
      },
      { key: "score", label: "Score", value: "71", sentence: null },
    ],
  },
} satisfies Meta<typeof ReadingsProse>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement }) => {
    // state: each reading is a sentence, and one with no sentence is left out
    const prose = within(canvasElement);
    await expect(
      prose.getByText(
        /^The buyer last wrote 2 days ago\. Stage: Proposal \(since 2\sDec\)\.$/,
      ),
    ).toBeVisible();
    await expect(prose.queryByText(/Score/)).toBeNull();
  },
};
