// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { MailAttention } from "./mailattention";

const meta: Meta<typeof MailAttention> = {
  title: "Records/Record 360/Mail attention",
  component: MailAttention,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

export const OwnerReview: StoryObj<typeof MailAttention> = {
  args: {
    id: "11111111-1111-4111-8111-111111111111",
    attention: {
      digest: "a".repeat(64),
      version: 1,
      category: "work",
      origin: "machine",
      reason: "decision",
      can_correct: true,
      fresh: true,
      requests: 1,
      promises: 0,
    },
  },
};
