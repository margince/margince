// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen } from "storybook/test";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ConversationHandlingDialog } from "./connectors.conversationhandling";

// A business messaging account's conversation handling, before anyone set it
// up: who answers a new conversation, and by when.

const ACCOUNT = {
  id: "c-1",
  name: "Brandt Service",
  readerTeamId: "team-1",
  teamName: "Service desk",
};

const meta: Meta<typeof ConversationHandlingDialog> = {
  title: "Settings/Data/Integrations/Conversation handling",
  component: ConversationHandlingDialog,
};
export default meta;
type Story = StoryObj<typeof ConversationHandlingDialog>;

function notSetUp() {
  installFetchStub({
    "GET /me": meRoute({ automation: ["read", "create", "update"] }),
    "GET /channel-connections/c-1/conversation-handling": () =>
      jsonResponse({ reader_ids: [] }),
  });
  return (
    <StoryProviders>
      <ConversationHandlingDialog account={ACCOUNT} onClose={() => {}} />
    </StoryProviders>
  );
}

export const NotSetUp: Story = {
  render: notSetUp,
  play: async () => {
    // state: the form is drawn only after the saved plan is read.
    await screen.findByDisplayValue(/Brandt Service/);
  },
};

export const NotSetUpPhone: Story = {
  tags: ["uat-phone"],
  render: notSetUp,
};
