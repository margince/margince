// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { StoryProviders } from "../../testing/story-utils";
import { ContractArrField } from "./contractarr";

function Field({ start }: Readonly<{ start: number }>) {
  const [minor, setMinor] = useState(start);
  return (
    <ContractArrField
      arrMinor={minor}
      currency="EUR"
      onChangeMinor={setMinor}
    />
  );
}

/** The recurring value of a contract, with the month it comes to. */
const meta: Meta<typeof Field> = {
  title: "Records/Company 360/Contract recurring value",
  component: Field,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof Field>;

export const EvenMonths: Story = { args: { start: 1_200_000 } };
/** Twelve of the month do not add back to the year, so it reads as approximate. */
export const ApproximateMonth: Story = { args: { start: 1_000_000 } };
export const NoRecurringValue: Story = { args: { start: 0 } };
