// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { browserZone } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import { ParkedVerbs } from "./scheduledsends.parked";
import { DeliveryLine } from "./scheduledsends.row";
import { SendStatusBadge } from "./scheduledsends.status";

// A message that fired and whose delivery the send checks parked. The status
// badge and the two verbs are read side by side. A parked message offers Send
// again once, and a message sent again or discarded reads differently.
const meta: Meta = {
  title: "Patterns/Scheduled queue parked delivery",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const parked: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63af2",
  status: "released",
  delivery_status: "parked",
  can_send_again: true,
  scheduled_at: "2026-08-20T09:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-19T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

/** A parked delivery offers Send again, and Discard behind the menu. */
export const SendAgainOrDiscard: Story = {
  render: () => (
    <StoryProviders>
      <SendStatusBadge send={parked} />
      <div className="scheduledsends-verbs">
        <ParkedVerbs
          send={parked}
          subject={parked.subject}
          onDiscard={() => {}}
        />
      </div>
    </StoryProviders>
  ),
};

/** A message that may not be sent again, a repeat among them, offers only Discard. */
export const NoSendAgain: Story = {
  render: () => (
    <StoryProviders>
      <ParkedVerbs
        send={{ ...parked, can_send_again: false }}
        subject={parked.subject}
        onDiscard={() => {}}
      />
    </StoryProviders>
  ),
};

/** A parked message the sender discarded reads "Not sent". */
export const Discarded: Story = {
  render: () => (
    <StoryProviders>
      <SendStatusBadge send={{ ...parked, status: "cancelled" }} />
    </StoryProviders>
  ),
};

/** A delivery the provider never confirmed reads "Not confirmed". */
export const NotConfirmed: Story = {
  render: () => (
    <StoryProviders>
      <SendStatusBadge
        send={{ ...parked, delivery_reason_code: "outcome_unknown" }}
      />
    </StoryProviders>
  ),
};

/** The row's delivery line for an unconfirmed send names the outcome and asks to check the conversation. */
export const NotConfirmedRow: Story = {
  render: () => (
    <StoryProviders>
      <DeliveryLine
        send={{ ...parked, delivery_reason_code: "outcome_unknown" }}
      />
    </StoryProviders>
  ),
};

/** A Telegram reply whose bot token was refused names Replace token, not a mailbox. */
export const BotTokenRefusedRow: Story = {
  render: () => (
    <StoryProviders>
      <DeliveryLine
        send={{
          ...parked,
          channel_provider: "telegram",
          delivery_reason_code: "connection_rejected",
        }}
      />
    </StoryProviders>
  ),
};
