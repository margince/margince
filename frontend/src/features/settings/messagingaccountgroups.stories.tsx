// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Plus } from "lucide-react";
import { Button } from "../../design-system/atoms";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderRow } from "../../design-system/providerrow";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MessagingAccountGroups } from "./messagingaccountgroups";
import { UNUSED_INSTALLATION_ROUTES } from "./settingspages.fixtures";

// The page passes in the capture feature's Dispact bot rows, its panels and its
// Add customer channel press; the stand-ins keep the story inside the settings
// feature.
const meta = {
  title: "Settings/Data/Integrations/Messaging account groups",
  component: MessagingAccountGroups,
  args: {
    dispactBot: () => (
      <ProviderRow
        mark={<ProviderMark providerKey="dispact" />}
        name="Dispact bot"
        status={{ tone: "default", label: "Not set up" }}
      />
    ),
    customerPanels: <section aria-label="Customer panels stand-in" />,
  },
  decorators: [
    (Story) => {
      installFetchStub({
        ...UNUSED_INSTALLATION_ROUTES,
        "GET /messenger/service": () => jsonResponse({ providers: [] }),
        "GET /me": meRoute({
          capture_settings: ["read", "update"],
          channel_connection: ["read", "create", "update"],
        }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
} satisfies Meta<typeof MessagingAccountGroups>;
export default meta;
type Story = StoryObj<typeof meta>;

export const WithAddCustomerChannel: Story = {
  args: {
    addCustomerChannel: (
      <Button aria-haspopup="dialog">
        <Plus aria-hidden /> Add customer channel
      </Button>
    ),
  },
};

export const ReadOnly: Story = {};

export const Dark: Story = {
  ...WithAddCustomerChannel,
  globals: { theme: "dark" },
};
