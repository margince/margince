// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { LeafValue } from "../lib/segmentpredicate";
import { StoryProviders } from "../testing/story-utils";
import { ListValue, NumberValue } from "./filtervalue.number";

const meta: Meta = {
  title: "Patterns/Filter value/Number",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function EditingOne({ start }: Readonly<{ start: LeafValue }>) {
  const [value, setValue] = useState<LeafValue>(start);
  return (
    <StoryProviders>
      <NumberValue value={value} onChange={setValue} label="Win probability" />
    </StoryProviders>
  );
}

function EditingList({
  type,
  start,
  label,
}: Readonly<{ type: "number" | "text"; start: LeafValue; label: string }>) {
  const [value, setValue] = useState<LeafValue>(start);
  return (
    <StoryProviders>
      <ListValue type={type} value={value} onChange={setValue} label={label} />
    </StoryProviders>
  );
}

export const OneNumber: Story = { render: () => <EditingOne start={12.5} /> };

/** The box keeps text that is no number, with the reason under it. */
export const RefusedNumber: Story = {
  render: () => <EditingOne start="about ten" />,
};

export const ListOfNumbers: Story = {
  render: () => (
    <EditingList type="number" start={[10, 25.5]} label="Win probability" />
  ),
};

export const ListOfWords: Story = {
  render: () => (
    <EditingList type="text" start={["Berlin", "Hamburg"]} label="City" />
  ),
};
