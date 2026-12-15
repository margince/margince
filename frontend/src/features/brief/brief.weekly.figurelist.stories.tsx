// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { FigureList } from "./brief.weekly.figurelist";
import "./brief.weekly.css";

// Figures down one column of the week's page: the name, the figure, and what
// it rests on. So a narrow column never has to fit a table.
const meta = {
  title: "Shell/Home/Weekly figure list",
  component: FigureList,
  args: {
    title: "Scorecard",
    rows: [
      { key: "won", label: "Won", value: "3", caption: "€84,000 in all" },
      { key: "lost", label: "Lost", value: "1" },
    ],
  },
} satisfies Meta<typeof FigureList>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement }) => {
    // state: each figure stands under its name, with what it rests on
    const list = within(canvasElement);
    await expect(
      list.getByRole("heading", { name: "Scorecard" }),
    ).toBeVisible();
    await expect(list.getByText("€84,000 in all")).toBeVisible();
  },
};
