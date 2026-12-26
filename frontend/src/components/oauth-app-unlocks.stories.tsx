// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { AppUnlocks } from "./oauth-app-unlocks";

const meta: Meta<typeof AppUnlocks> = {
  title: "Settings/Company/Sign-in and security/What an app unlocks",
  component: AppUnlocks,
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof AppUnlocks>;

export const MailAndCalendar: Story = { args: { provider: "google" } };

export const InTheAppsRow: Story = {
  args: { provider: "microsoft", dense: true },
};
