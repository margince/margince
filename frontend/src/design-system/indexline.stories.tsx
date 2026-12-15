// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { IndexLine } from "./indexline";

// A paper's index: each state's count, then the figure that closes the line.
const meta: Meta<typeof IndexLine> = {
  title: "Components/Text and data display/Index line",
  component: IndexLine,
};
export default meta;

type Story = StoryObj<typeof IndexLine>;

const press = () => undefined;

export const Default: Story = {
  args: {
    label: "Work by state",
    entries: [
      { key: "act", label: "Act now", count: 5, onPress: press },
      { key: "sug", label: "Suggested", count: 3, onPress: press },
      { key: "rev", label: "Review", count: 5, onPress: press },
      { key: "sch", label: "Scheduled", count: 4, onPress: press },
      { key: "wai", label: "Waiting", count: 4, onPress: press },
    ],
    figure: "€2.77m in play",
  },
};

export const Phone: Story = {
  ...Default,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, the line wraps between entries and never inside one
    const entries = within(canvasElement).getAllByRole("listitem");
    const line = entries[0]?.getBoundingClientRect().height;
    for (const entry of entries) {
      await expect(entry.getBoundingClientRect().height).toBe(line);
    }
  },
};

export const Dark: Story = { ...Default, globals: { theme: "dark" } };
