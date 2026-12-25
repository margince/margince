// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { WorkGroup } from "../../design-system/workrow";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";

const meta = {
  title: "Records/Worklist/Business reply",
  component: WorklistRow,
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="worklist">
          <WorkGroup heading="Now">
            <Story />
          </WorkGroup>
        </div>
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof WorklistRow>;
export default meta;
type Story = StoryObj<typeof meta>;

export const LatestCustomerMessage: Story = {
  render: (args) => {
    installFetchStub({ "GET /me": meRoute({}) });
    return <WorklistRow {...args} />;
  },
  args: {
    owner: "",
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
};

export const TelegramReplyWindowClosed: Story = {
  args: {
    owner: "",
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
  render: (args) => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { activity: ["read", "create"] } })),
    });
    return <WorklistRow {...args} />;
  },
};
