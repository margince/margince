// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Mail, Phone, Trash2 } from ".";

const meta: Meta<typeof Mail> = {
  title: "Components/Images and icons/Line icon",
  component: Mail,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof Mail>;

/** The size is the caller's. The line keeps its width on the grid, so a small
 *  icon draws a thinner one. */
export const Sizes: Story = {
  render: () => (
    <div
      style={{ display: "flex", alignItems: "center", gap: "var(--space-4)" }}
    >
      {[14, 16, 20, 24].map((size) => (
        <Mail key={size} size={size} />
      ))}
    </div>
  ),
};

/** The ink is the text's own, and a label makes the icon an image with a name. */
export const InkAndName: Story = {
  render: () => (
    <div style={{ display: "flex", gap: "var(--space-4)" }}>
      <span style={{ color: "var(--textPrimary)" }}>
        <Phone aria-label="Call" />
      </span>
      <span style={{ color: "var(--accentText)" }}>
        <Mail aria-label="Email" />
      </span>
      <span style={{ color: "var(--dangerText)" }}>
        <Trash2 aria-label="Delete" strokeWidth={1.5} />
      </span>
    </div>
  ),
};
