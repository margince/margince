// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealMarginceChangesCard } from "./dealmarginchanges";

// The deal's "Changes by Margince" card: each row is a sentence Margince wrote
// about a change it made, set in its voice, with the Undo beside it.

type Changes = components["schemas"]["DealMarginceChanges"];

const DEAL_ID = "01a03000-0000-7000-8000-000000000003";

const CHANGES: Changes = {
  changes: [
    {
      id: "01a03000-0000-7000-8000-0000000000a1",
      kind: "deal_close_lost",
      summary: "No word from the customer for 196 days",
      occurred_at: "2026-11-20T02:00:00Z",
      subject: { type: "deal", id: DEAL_ID, label: "Fleet telematics rollout" },
      undo: {
        audit_log_id: "01a03000-0000-7000-8000-0000000000a1",
        version: 7,
        reversed: false,
      },
    },
  ],
};

const meta: Meta = {
  title: "Records/Deal 360/Changes by Margince",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const Changes: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET /deals/${DEAL_ID}/margince-changes`]: () => jsonResponse(CHANGES),
    });
    return (
      <StoryProviders>
        <DealMarginceChangesCard dealId={DEAL_ID} canWrite />
      </StoryProviders>
    );
  },
};
