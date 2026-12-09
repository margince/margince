// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { PaletteAskDocuments } from "./palettechrome";

const meta: Meta<typeof PaletteAskDocuments> = {
  title: "Shell/Palette ask row",
  component: PaletteAskDocuments,
  render: (args) => (
    <LocaleProvider initial="en">
      <div className="palette-list">
        <PaletteAskDocuments {...args} />
      </div>
    </LocaleProvider>
  ),
  args: { heading: "Ask Margince", onAsk: fn() },
};
export default meta;
type Story = StoryObj<typeof PaletteAskDocuments>;

export const UnderAHeading: Story = {};
// The results page ends its panel with the row alone.
export const Bare: Story = { args: { heading: null } };
export const BareDark: Story = { ...Bare, globals: { theme: "dark" } };
