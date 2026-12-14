// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ArchivedBadge } from "./archivedbadge";

const meta = {
  title: "Patterns/Record list/Archived badge",
  component: ArchivedBadge,
  parameters: { layout: "padded" },
} satisfies Meta<typeof ArchivedBadge>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Archived: Story = {};

// A merged lead leaves the list by another way, in the same look.
export const Labelled: Story = { args: { label: "Merged" } };
