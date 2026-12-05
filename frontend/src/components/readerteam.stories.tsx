// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { StoryProviders } from "../testing/story-utils";
import { TeamPicker } from "./readerteam";

const sales = { id: "018f3a1b-0000-7000-8000-0000000000a1", name: "Sales" };
const teams = [
  sales,
  { id: "018f3a1b-0000-7000-8000-0000000000a2", name: "Support" },
];
const earlierHint = englishCopy["connectors.tgbiz.earlierTeam"].replace(
  "{team}",
  "Sales",
);

function Picker({ hint }: Readonly<{ hint?: string }>) {
  const [value, setValue] = useState(sales.id);
  return (
    <TeamPicker teams={teams} value={value} onChange={setValue} hint={hint} />
  );
}

const meta: Meta = {
  title: "Patterns/Reader team",
  component: TeamPicker,
};
export default meta;
type Story = StoryObj;

export const Plain: Story = {
  render: () => (
    <StoryProviders>
      <Picker />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: a first pick names no earlier team
    const picker = await within(canvasElement).findByRole("combobox");
    await expect(picker).toHaveTextContent("Sales");
    await expect(picker).not.toHaveAccessibleDescription(earlierHint);
  },
};

export const WithEarlierTeam: Story = {
  render: () => (
    <StoryProviders>
      <Picker hint={earlierHint} />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the hint names the team that read the account before
    const picker = await within(canvasElement).findByRole("combobox");
    await expect(picker).toHaveAccessibleDescription(earlierHint);
  },
};
