// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { browserZone } from "../format/timezone";
import { freshDraft } from "../lib/activitybody";
import { LogSubmit } from "./logactivity.submit";

const meta: Meta<typeof LogSubmit> = {
  title: "Patterns/Log button",
  component: LogSubmit,
  args: {
    formId: "log",
    label: "Log",
    draft: {
      ...freshDraft(browserZone(), "meeting"),
      subject: "Pricing review",
    },
    noAttendee: true,
    noChannel: false,
    filing: { blocked: false },
    pending: false,
    logged: false,
  },
};
export default meta;
type Story = StoryObj<typeof LogSubmit>;
export const SaysWhatIsMissing: Story = {};
export const SaysWhatIsMissingDark: Story = { globals: { theme: "dark" } };
