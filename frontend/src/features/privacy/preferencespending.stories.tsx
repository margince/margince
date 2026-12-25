// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import type { PurposeView } from "./preferences.logic";
import { type ChoiceOutcome, PendingConfirmations } from "./preferencespending";
import "./preferences.css";

function purpose(key: string, label: string): PurposeView {
  return {
    key,
    label,
    state: "unknown",
    locked: false,
    choice: "opted_out",
    can_opt_in: false,
    grant_needs_confirmation: true,
  };
}

const purposes = [
  purpose("marketing_email", "Product updates"),
  purpose("events", "Events"),
  purpose("customer_survey", "Customer surveys"),
  purpose("partner_offers", "Partner offers"),
];

const meta: Meta<typeof PendingConfirmations> = {
  title: "Signed out/Email preference centre/Choices not applied",
  component: PendingConfirmations,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof PendingConfirmations>;

const drawn = (outcomes: readonly ChoiceOutcome[]): Story => ({
  render: () => (
    <StoryProviders>
      <PendingConfirmations outcomes={outcomes} purposes={purposes} />
    </StoryProviders>
  ),
});

/** The subscribe was taken, and it counts once the mailed link is opened. */
export const ConfirmationSent: Story = drawn([
  { purpose_key: "marketing_email", reason: "confirmation_sent" },
  { purpose_key: "events", reason: "confirmation_sent" },
]);

/** Every reason at once, with a code this build does not know. */
export const EveryReason: Story = drawn([
  { purpose_key: "marketing_email", reason: "confirmation_sent" },
  { purpose_key: "events", reason: "confirmation_unavailable" },
  { purpose_key: "customer_survey", reason: "cannot_grant" },
  { purpose_key: "partner_offers", reason: "awaiting_review" },
]);
