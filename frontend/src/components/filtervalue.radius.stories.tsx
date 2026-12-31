// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { LeafValue } from "../lib/segmentpredicate";
import { StoryProviders } from "../testing/story-utils";
import { RadiusValue } from "./filtervalue.radius";

const meta: Meta<typeof RadiusValue> = {
  title: "Patterns/Filter value/Radius",
  component: RadiusValue,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof RadiusValue>;

function Editing({ start }: Readonly<{ start: LeafValue }>) {
  const [value, setValue] = useState<LeafValue>(start);
  return (
    <StoryProviders>
      <RadiusValue value={value} onChange={setValue} label="Location" />
    </StoryProviders>
  );
}

export const AroundAPlace: Story = {
  render: () => (
    <Editing
      start={{ lat: 48.77, lon: 9.18, radius_km: 50, label: "Stuttgart" }}
    />
  ),
};

export const Empty: Story = { render: () => <Editing start="" /> };
