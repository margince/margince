// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { ScreenFrame } from "./App.shell";

const meta: Meta<typeof ScreenFrame> = {
  title: "Shell/Screen frame",
  component: ScreenFrame,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof ScreenFrame>;

// A unit's screen in an allowed frame: no rail and no top bar, only the page.
export const Embedded: Story = {
  args: {
    embedded: true,
    hold: { held: false, turnedAway: false },
    onOpenSearch: fn(),
    children: <p className="t-body">A unit's own screen, drawn by its host.</p>,
  },
};
