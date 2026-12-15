// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ApprovalDecisionDrawer } from "./approvaldrawer";

// The drawer a notice or a receipt line opens onto one pending decision.

const meta: Meta = {
  title: "Patterns/Decision drawer",
};
export default meta;

type Story = StoryObj;

function openRender() {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"] }),
    "GET /approvals/ap-1": () =>
      jsonResponse({
        id: "ap-1",
        kind: "close_date_correction",
        status: "pending",
        summary: "Confirm the real close date",
        proposed_by: "system:close-date",
        proposed_change: {
          deal_id: "d1",
          expected_close_date: "2026-11-15",
          basis: "Nobody has answered since 5 August.",
        },
        created_at: "2026-08-20T09:00:00Z",
        target_entity_type: "deal",
        target_entity_id: "d1",
      }),
  });
  return (
    <StoryProviders>
      <ApprovalDecisionDrawer approvalId="ap-1" open onClose={() => {}} />
    </StoryProviders>
  );
}

async function decisionOnScreen() {
  // state: the drawer fills once the worklist read answers
  const drawer = await within(document.body).findByRole("dialog", {
    name: en["worklist.decision.title"],
  });
  await within(drawer).findByText("Confirm the real close date");
}

export const Open: Story = {
  render: openRender,
  play: decisionOnScreen,
};

export const OpenDark: Story = {
  globals: { theme: "dark" },
  render: openRender,
  play: decisionOnScreen,
};

function refusedRender(status: 404 | 500) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /approvals/ap-1": () =>
        jsonResponse(
          {
            type: "about:blank",
            title: status === 404 ? "Not Found" : "Internal Server Error",
            status,
            code: status === 404 ? "not_found" : "internal",
          },
          status,
        ),
    });
    return (
      <StoryProviders>
        <ApprovalDecisionDrawer approvalId="ap-1" open onClose={() => {}} />
      </StoryProviders>
    );
  };
}

// A notice can outlive its request: answered or withdrawn reads as gone.
export const AnsweredOrWithdrawn: Story = { render: refusedRender(404) };

export const FailedToLoad: Story = { render: refusedRender(500) };
