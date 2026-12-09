// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en } from "../i18n/en";
import { type ChannelReplyProps, useChannelReply } from "../lib/channelreply";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { ChannelReplyHost } from "./channelreplyhost";

// A surface outside mail: it reaches the composer's Reply only through the host.
function ChatMessageRow(props: ChannelReplyProps) {
  const reply = useChannelReply();
  return reply === null ? null : reply(props);
}

const meta: Meta = { title: "Shell/Reply to a chat message" };
export default meta;
type Story = StoryObj;

export const WindowClosed: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["read", "create"] }) });
    return (
      <StoryProviders>
        <ChannelReplyHost>
          <ChatMessageRow
            activityId="demo-message"
            kind="message"
            channelProvider="telegram"
            entityType="contact"
            entityId="demo-customer"
            businessReply={{
              anchor_id: "demo-message",
              refusal: "window_closed",
            }}
          />
        </ChannelReplyHost>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the hosted Reply loads the composer and keeps the refusal's Reply.
    await expect(
      await within(canvasElement).findByRole("button", {
        name: en["compose.reply"],
      }),
    ).toBeVisible();
  },
};

export const WindowClosedDark: Story = {
  ...WindowClosed,
  globals: { theme: "dark" },
};
