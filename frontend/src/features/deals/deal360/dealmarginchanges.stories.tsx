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

// The deal's "Changes by Margince" card. Each row is Margince's own sentence
// about a change it made, with the Undo beside it.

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

const REVIEW: Changes = {
  changes: [],
  review: {
    checked_at: "2026-11-19T02:00:00Z",
    missed: { at: "2026-11-20T02:00:00Z", result: "failed" },
    closing: {
      why: "meeting_ahead",
      meeting: {
        id: "01a03000-0000-7000-8000-0000000000b1",
        subject: "Rollout workshop",
        occurred_at: "2026-11-27T09:00:00Z",
        occurred_precision: "instant",
        answerable: true,
      },
    },
    messages: [
      {
        activity: {
          id: "01a03000-0000-7000-8000-0000000000b2",
          subject: "Price for the new depot",
          occurred_at: "2026-11-18T09:00:00Z",
          occurred_precision: "instant",
          answerable: true,
        },
        why: "unclear_deal",
        shared: false,
      },
    ],
  },
};

export const Review: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET /deals/${DEAL_ID}/margince-changes`]: () => jsonResponse(REVIEW),
    });
    return (
      <StoryProviders>
        <DealMarginceChangesCard dealId={DEAL_ID} canWrite />
      </StoryProviders>
    );
  },
};
