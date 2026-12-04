// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import type { components } from "../api/schema";
import { en as englishCopy } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { ChannelSyncSettings } from "./channelsyncsettings";
import { MessengerStory } from "./messenger/messenger.stories.testkit";
import {
  messengerContext,
  messengerScope,
} from "./messenger/messenger.testkit";

const meta = {
  title: "Records/Team chat/Sync settings",
  component: ChannelSyncSettings,
} satisfies Meta<typeof ChannelSyncSettings>;
export default meta;
type Story = StoryObj<typeof meta>;
export const InboundOnly: Story = {
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({}) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: {
    channel: {
      id: "018f3a1b-0000-7000-8000-00000000c101",
      provider: "dispact",
      channel_slug: "berlin-pilot",
      channel_name: "Berlin pilot",
      channel_url: "https://chat.example.test/berlin-pilot",
      verbosity: "important",
      status: "active",
      save_channel_updates: true,
      send_crm_updates: false,
      created_at: "2026-06-01T09:00:00Z",
    },
    recordType: "deal",
    recordId: "018f3a1b-0000-7000-8000-00000000c001",
    onClose: () => {},
    onSaved: () => {},
    children: null,
  },
};

const slackChannel: components["schemas"]["ChannelLink"] = {
  id: "018f3a1b-0000-7000-8000-00000000c002",
  provider: "slack",
  channel_slug: messengerContext.conversation.id,
  channel_name: messengerContext.conversation.name,
  channel_url: "https://chat.example.test/channels/pilot",
  verbosity: "important",
  status: "active",
  native_identity: true,
  save_channel_updates: true,
  send_crm_updates: false,
  created_at: "2026-06-01T09:00:00Z",
};

const slackLinked: Story["decorators"] = [
  (Story) => (
    <MessengerStory
      linked
      routes={{
        [`PATCH /channel-links/deal/${messengerScope.id}`]: () =>
          jsonResponse({
            state: "linked",
            link: { ...slackChannel, root_id: "1" },
          }),
      }}
    >
      <Story />
    </MessengerStory>
  ),
];

export const OneConversationChoice: Story = {
  decorators: slackLinked,
  args: {
    ...InboundOnly.args,
    channel: slackChannel,
    recordId: messengerScope.id,
  },
  play: async () => {
    // state: the conversation list opens only once its checkbox is ticked
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("checkbox", {
        name: englishCopy["channelLink.followOne"],
      }),
    );
    const picker = await screen.findByRole("combobox", {
      name: englishCopy["channelLink.chooseConversation"],
    });
    await waitFor(() => expect(picker).toBeVisible());
  },
};

export const FollowsOneConversation: Story = {
  decorators: slackLinked,
  args: {
    ...InboundOnly.args,
    channel: { ...slackChannel, root_id: "1" },
    recordId: messengerScope.id,
  },
};

export const OneConversationChoiceDark: Story = {
  ...OneConversationChoice,
  globals: { theme: "dark" },
};

export const FollowsOneConversationDark: Story = {
  ...FollowsOneConversation,
  globals: { theme: "dark" },
};
