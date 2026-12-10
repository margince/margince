// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { browserZone } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import {
  offersTryAgain,
  UndeliveredLine,
  UndeliveredVerbs,
} from "./scheduledsends.undelivered";

// A message that fired but has not begun its handover to the provider. The
// line names the attempt, and the two verbs try again now or stop it when the
// server allows it.
const meta: Meta = {
  title: "Patterns/Scheduled queue undelivered",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const undelivered: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63af3",
  status: "released",
  delivery_status: "in_progress",
  delivery_handover_started: false,
  delivery_attempts: 2,
  delivery_max_attempts: 5,
  can_retry_delivery: true,
  can_cancel_delivery: true,
  scheduled_at: "2026-08-20T09:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-19T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

/** A retried message names its attempt and offers Try again now and Cancel sending. */
export const RetryOrCancel: Story = {
  render: () => (
    <StoryProviders>
      <UndeliveredLine send={undelivered} />
      <UndeliveredVerbs send={undelivered} subject={undelivered.subject} />
    </StoryProviders>
  ),
};

/** Once an attempt began the handover, only Try again now is offered. */
export const RetryAfterHandover: Story = {
  render: () => (
    <StoryProviders>
      <UndeliveredVerbs
        send={{
          ...undelivered,
          delivery_handover_started: true,
          can_cancel_delivery: false,
        }}
        subject={undelivered.subject}
      />
    </StoryProviders>
  ),
};

/** A message an agent wrote says it has not left, and offers its seat no action. */
export const AgentWritten: Story = {
  render: () => {
    const agentWrote = {
      ...undelivered,
      can_retry_delivery: false,
      can_cancel_delivery: false,
    };
    return (
      <StoryProviders>
        <UndeliveredLine send={agentWrote} />
        {offersTryAgain(agentWrote) && (
          <UndeliveredVerbs send={agentWrote} subject={agentWrote.subject} />
        )}
      </StoryProviders>
    );
  },
};

/** A message before its first attempt says only that it has not left. */
export const FirstAttempt: Story = {
  render: () => (
    <StoryProviders>
      <UndeliveredLine send={{ ...undelivered, delivery_attempts: 0 }} />
    </StoryProviders>
  ),
};
