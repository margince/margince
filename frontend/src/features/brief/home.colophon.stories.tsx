// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { EditionColophon } from "./home.colophon";

// The foot of a paper's centre column: the end line, the imprint, and a
// correction when a part of the edition failed.
const meta = {
  title: "Shell/Home/Colophon",
  component: EditionColophon,
  args: {
    end: "End of today's edition",
    verb: { label: "Work through 37", onPress: () => {} },
    imprint: [
      "Edition of 04:08",
      "Written by Margince by fixed rules",
      "Deals, leads and tasks as of 14:31",
    ],
  },
} satisfies Meta<typeof EditionColophon>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Edition: Story = {
  play: async ({ canvasElement }) => {
    // state: the closing line ends on the way into the morning's work
    const page = within(canvasElement);
    await expect(
      page.getByRole("button", { name: "Work through 37 ▸" }),
    ).toBeVisible();
  },
};

export const Corrected: Story = {
  args: { corrections: ["Morning brief ranking failed at 04:08."] },
  play: async ({ canvasElement }) => {
    // state: a correction prints under the edition's line, in its own words
    await expect(
      within(canvasElement).getByText("Morning brief ranking failed at 04:08."),
    ).toBeVisible();
  },
};
