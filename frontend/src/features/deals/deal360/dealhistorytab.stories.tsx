// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import type { components } from "../../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealHistoryTab } from "./dealhistorytab";

// The deal's History tab as it opens: the whole chronology under its filters.

const DEAL: components["schemas"]["Deal"] = {
  id: "d-1",
  name: "Fleet retrofit",
  status: "open",
  source: "manual",
  captured_by: "human:u-1",
  version: 3,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-20T08:00:00Z",
} as components["schemas"]["Deal"];

const CALL = {
  id: "a-1",
  kind: "call",
  subject: "Renewal check-in",
  direction: "outbound",
  occurred_at: "2026-08-11T12:00:00Z",
  is_done: true,
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-08-11T12:00:00Z",
  updated_at: "2026-08-11T12:00:00Z",
};

const meta: Meta<typeof DealHistoryTab> = {
  title: "Records/Deal 360/History",
  component: DealHistoryTab,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof DealHistoryTab>;

export const OneCall: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
      "GET /activities": () =>
        jsonResponse({ data: [CALL], page: { has_more: false } }),
    });
    return (
      <StoryProviders>
        <DealHistoryTab deal={DEAL} onOpenEmail={() => {}} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the row is drawn only after the activity read answers.
    await within(canvasElement).findByText("Renewal check-in");
  },
};
