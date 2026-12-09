// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { rowHref } from "../../lib/worklistcopy";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { BusinessReplyLine } from "./worklist.businessreply";

const meta = {
  title: "Records/Worklist/Business reply",
  component: BusinessReplyLine,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof BusinessReplyLine>;
export default meta;
type Story = StoryObj<typeof meta>;

export const LatestCustomerMessage: Story = {
  args: {
    item: {
      occurred_precision: "instant",
      source: "task",
      id: "demo-reply-task",
      title: "Reply to customer message",
      task_type: "reply",
      consequence: "buyer_waits",
      category: "tasks",
      level: 4,
      because: [],
      actions: ["open", "take", "complete"],
      subject: { type: "contact", id: "demo-customer", label: "Dana Buyer" },
      business_reply: {
        provider: "whatsapp",
        account: "Sales desk",
        received_at: "2026-11-30T09:15:00Z",
        thread_key: "whatsapp:biz:demo-number:15550100100",
        preview: "Can we move the delivery to Thursday?",
        native_url: "https://wa.me/15550100100",
      },
    },
  },
  render: ({ item }) => <BusinessReplyLine item={item} href={rowHref(item)} />,
};

export const TelegramReplyWindowClosed: Story = {
  args: {
    item: {
      ...LatestCustomerMessage.args.item,
      business_reply: {
        provider: "telegram",
        account: "Sales desk",
        received_at: "2026-11-28T09:15:00Z",
        thread_key: "telegram:biz:880001:990001",
        preview: "Can we move the delivery to Thursday?",
        reply: { anchor_id: "demo-message", refusal: "window_closed" },
      },
    },
  },
  // The refused Reply shows only to a reader who may write an activity.
  render: ({ item }) => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { activity: ["read", "create"] } })),
    });
    return <BusinessReplyLine item={item} href={rowHref(item)} />;
  },
};
