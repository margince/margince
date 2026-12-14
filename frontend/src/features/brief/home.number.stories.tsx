// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import "./home.css";
import { HomeNumber } from "./home.number";

// The buyer's main number beside Call on a desktop Home row, as text to copy.
// A phone dials from the control, so home.css hides the number there.
const meta: Meta<typeof HomeNumber> = {
  title: "Shell/Home/Call number",
  component: HomeNumber,
};
export default meta;

type Story = StoryObj<typeof HomeNumber>;

export const Desktop: Story = { args: { phone: "+49 30 1234 5678" } };
