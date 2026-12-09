// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BotEntity } from "./connectors.botentity";

// The line under a Telegram bot's row that names the legal entity it speaks
// for. It shows only once the company trades as more than one entity.
const meta: Meta<typeof BotEntity> = {
  title: "Settings/Data/Integrations/Telegram bot legal entity",
  component: BotEntity,
};
export default meta;
type Story = StoryObj<typeof BotEntity>;

const legalEntity = (id: string, name: string, isDefault: boolean) => ({
  id,
  is_default: isDefault,
  display_name: name,
  address: {},
  member_count: 0,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
});

const acme = legalEntity("018f3a1b-0000-7000-8000-0000000000e1", "Acme", true);
const wien = legalEntity(
  "018f3a1b-0000-7000-8000-0000000000e2",
  "Acme Wien",
  false,
);

const salesBot = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "connected",
  version: 1,
  legalEntityId: wien.id,
} as const;

function entityStory(allow: Parameters<typeof stubWithSession>[1]) {
  return () => {
    stubWithSession(
      { "GET /legal-entities": () => jsonResponse({ data: [acme, wien] }) },
      allow,
    );
    return (
      <StoryProviders>
        <BotEntity connection={salesBot} name="Telegram" />
      </StoryProviders>
    );
  };
}

// An administrator sees the second of two entities with its picker.
export const TwoLegalEntities: Story = {
  render: entityStory({
    channel_connection: ["read", "update"],
    legal_entity: ["read"],
  }),
};

// A member who may not change the bot reads the entity without the picker.
export const TwoLegalEntitiesReadOnly: Story = {
  render: entityStory({
    channel_connection: ["read"],
    legal_entity: ["read"],
  }),
};

export const TwoLegalEntitiesDark: Story = {
  globals: { theme: "dark" },
  render: entityStory({
    channel_connection: ["read", "update"],
    legal_entity: ["read"],
  }),
};
