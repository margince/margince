// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { Lead } from "./leads";
import { useLeadPatch } from "./leads.patch";
import { LeadStageChip } from "./leadstagechip";

// The lead's status in its head, opening the ladder with the day it entered
// each rung, and Qualify and Disqualify.

const meta: Meta = {
  title: "Records/Leads/Stage chip",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const lead: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  email: "jonas@nordwind.example",
  status: "contacted",
  score: 35,
  source: "manual",
  captured_by: "human:u-1",
  writable: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-02T09:00:00Z",
};

function Chip() {
  const writer = useLeadPatch(lead, lead.id, () => undefined);
  return (
    <LeadStageChip
      lead={lead}
      writer={writer}
      terminalReasonId="lead-terminal"
      asOf="2026-06-06T15:00:00Z"
      onQualify={() => undefined}
      onDisqualify={() => undefined}
    />
  );
}

export const Opened: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"] }),
      "GET /field-history": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <Chip />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the chip opens the ladder in its panel
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: /Contacted/ }),
    );
    await expect(
      within(canvasElement.ownerDocument.body).getByRole("dialog"),
    ).toBeVisible();
  },
};
