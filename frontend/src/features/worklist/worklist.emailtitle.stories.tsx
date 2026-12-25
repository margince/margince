// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { WorkGroup } from "../../design-system/workrow";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import { WorklistRow } from "./worklist.row";

type EmailSummary = components["schemas"]["EmailSummary"];

const MESSAGE_ID = "01a05500-0000-7000-8000-0000000000e1";

function waiting(over: Partial<EmailSummary>) {
  return row({
    id: MESSAGE_ID,
    source: "customer_waiting",
    category: "customer_waiting",
    level: 1,
    consequence: "buyer_waits",
    title: "Re: the renewal quote",
    email_summary: {
      activity_id: MESSAGE_ID,
      occurred_at: "2026-08-29T09:15:00Z",
      occurred_precision: "instant",
      version: 4,
      subject: "Re: the renewal quote",
      preview: "Can you hold the price until Friday?",
      counterparty: "Dana Buyer",
      direction: "inbound",
      display_status: "team",
      move: "needs_reply",
      attachment_count: 0,
      ...over,
    },
  });
}

const meta = {
  title: "Records/Worklist/Mail row",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;
type Story = StoryObj;

function inbox(over: Partial<EmailSummary>) {
  installFetchStub({ "GET /me": meRoute({}) });
  return (
    <StoryProviders>
      <WorkGroup heading="Now">
        <WorklistRow
          key="mail"
          item={waiting(over)}
          owner=""
          onOpenEmail={() => undefined}
        />
      </WorkGroup>
    </StoryProviders>
  );
}

// The sender names the row, the subject stands under it, and a press opens the mail.
export const ReceivedAtAnInstant: Story = { render: () => inbox({}) };

// A message logged by its day alone names the date and no clock time.
export const OnlyItsDayKnown: Story = {
  render: () =>
    inbox({
      occurred_at: "2026-08-29T12:00:00Z",
      occurred_precision: "day",
    }),
};
