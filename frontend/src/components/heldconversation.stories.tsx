// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { HeldConversationAnswers } from "./heldconversation";

type Activity = components["schemas"]["Activity"];

const meta: Meta<typeof HeldConversationAnswers> = {
  title: "Patterns/Held conversation answers",
  component: HeldConversationAnswers,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ activity: ["read", "update"] }),
        "GET /activities/mail-1": () =>
          jsonResponse({ id: "mail-1", kind: "email", thread_key: "thread-a" }),
        "GET /deals/d-1": () => jsonResponse({ id: "d-1", owner_id: "u-2" }),
      });
      return (
        <StoryProviders>
          <div style={{ display: "flex", gap: "0.5rem", flexWrap: "wrap" }}>
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof HeldConversationAnswers>;

const task: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  subject: "Decide who can read a conversation on this deal",
  occurred_at: "2026-09-08T09:00:00Z",
  is_done: false,
  task_type: "review",
  source_system: "holder_review",
  source_activity_id: "mail-1",
  links: [{ entity_type: "deal", entity_id: "d-1" }],
  source: "automation",
  captured_by: "system:deal-standing",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

/** The holder of a mailbox that imported the conversation may give all three. */
export const AllThree: Story = {
  args: {
    task: {
      ...task,
      held_conversation_answers: ["share", "keep_private", "not_about_deal"],
    },
  },
};

/** The colleague who works a shared mailbox can only take the conversation off the deal. */
export const SharedMailbox: Story = {
  args: { task: { ...task, held_conversation_answers: ["not_about_deal"] } },
};
