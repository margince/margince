// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  emptyListAnswer,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { PaneFacts } from "./worklist.pane";
import type { WorklistItem } from "./worklist.queries";

// Who the row is with: how long the silence has run in both directions.

const CONTACT = "01a05500-0000-7000-8000-0000000000aa";

function contactRow(): WorklistItem {
  return {
    id: "one",
    title: "Kirsten Vogel is waiting on an answer",
    subject: { type: "contact", id: CONTACT, label: "Kirsten Vogel" },
    source: "contact_case",
    category: "customer_waiting",
    level: 2,
    actions: [],
    because: [],
    consequence: "buyer_waits",
    occurred_precision: "instant",
  };
}

function stub360(answer: () => Promise<Response>) {
  globalThis.fetch = (async (input: RequestInfo | URL): Promise<Response> => {
    const url = String(input instanceof Request ? input.url : input);
    return url.includes("/360") ? answer() : emptyListAnswer(input);
  }) as typeof fetch;
}

function frame(item: WorklistItem, answer: () => Promise<Response>) {
  stub360(answer);
  return (
    <StoryProviders>
      <div style={{ maxWidth: 360 }}>
        <PaneFacts item={item} />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof PaneFacts> = {
  title: "Records/Worklist/Pane facts",
  component: PaneFacts,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof PaneFacts>;

/** Both directions answered: the rep wrote last, and the customer has been
 *  quiet since. */
export const BothSidesSpoken: Story = {
  render: () =>
    frame(contactRow(), async () =>
      jsonResponse({
        contact: { id: CONTACT, full_name: "Kirsten Vogel" },
        last_inbound_at: "2026-03-14T08:12:00Z",
        last_outbound_at: "2026-08-30T16:40:00Z",
      }),
    ),
};

/** Nobody has ever answered them. "Never" is the reading, not a blank. */
export const NeverAnswered: Story = {
  render: () =>
    frame(contactRow(), async () =>
      jsonResponse({
        contact: { id: CONTACT, full_name: "Kirsten Vogel" },
        last_inbound_at: "2026-08-30T16:40:00Z",
        last_outbound_at: null,
      }),
    ),
};

/** The read failed: the pane says so and offers the retry. */
export const CouldNotBeRead: Story = {
  render: () =>
    frame(contactRow(), async () =>
      jsonResponse({ title: "Upstream failed" }, 502),
    ),
};
