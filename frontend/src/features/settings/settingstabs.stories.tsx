// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { SETTINGS_PAGES } from "../../lib/settingscatalog";
import { StoryProviders } from "../../testing/story-utils";
import { SettingsTabStrip } from "./settingstabs";

const connections = SETTINGS_PAGES.find((page) => page.id === "connections");
if (!connections) throw new Error("Missing Connections settings page");

const meta: Meta<typeof SettingsTabStrip> = {
  title: "Settings/You/Connections/Tabs",
  component: SettingsTabStrip,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

export const Messenger: StoryObj<typeof meta> = {
  args: { page: connections, tabs: connections.tabs, current: "messenger" },
};
