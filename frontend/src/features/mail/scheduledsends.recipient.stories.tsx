// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { browserZone } from "../../format/timezone";
import { StoryProviders } from "../../testing/story-utils";
import type { ScheduledSend } from "./scheduledqueue";
import { Recipient } from "./scheduledsends.recipient";

// Who a scheduled message goes to, as its row says it.
const meta: Meta = {
  title: "Patterns/Scheduled message recipient",
  component: Recipient,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const ADDRESS = "lena.fischer@brandt.example";

const message: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: "2026-09-01T09:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: [ADDRESS],
  version: 1,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

const named = (company_name?: string): ScheduledSend => ({
  ...message,
  recipient_contacts: [
    {
      address: ADDRESS,
      contact: { id: "contact-1", name: "Lena Fischer", company_name },
    },
  ],
});

const line = (send: ScheduledSend) => () => (
  <StoryProviders>
    <p className="t-caption">
      <Recipient send={send} />
    </p>
  </StoryProviders>
);

/** The address is on hover. */
export const NameAndCompany: Story = { render: line(named("Brandt GmbH")) };

export const NameAlone: Story = { render: line(named()) };

export const SeveralRecipients: Story = {
  render: line({
    ...named("Brandt GmbH"),
    to: [ADDRESS, "ops@brandt.example", "cfo@brandt.example"],
  }),
};

/** An address with no contact the reader may read. */
export const AddressOnly: Story = { render: line(message) };
