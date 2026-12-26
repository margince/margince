// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { ThemeToggle } from "./theme-toggle";

const meta: Meta<typeof ThemeToggle> = {
  title: "Components/Forms and input/Theme toggle",
  component: ThemeToggle,
  parameters: { layout: "padded" },
  render: () => (
    <StoryProviders>
      <ThemeToggle />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof ThemeToggle>;

/** It shows the appearance the next press gives. */
export const Default: Story = {};
