// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadFocusPane } from "./leadfocus.pane";
import type { Lead } from "./leads";

// The lead's own Focus card as Home's Worklist drawer draws it, without verbs.
// The card's skeleton stands in while the read is out.
const meta: Meta = {
  title: "Records/Lead/Focus card in a pane",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const lead: Lead = {
  id: "l-1",
  full_name: "Lan Bui",
  email: "lan@saigon-freight.example",
  company_name: "Saigon Freight",
  status: "new",
  score: 35,
  source: "web_form",
  web_form_name: "Fleet demo request",
  captured_by: "human:u-1",
  writable: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

function pane(routes: Parameters<typeof installFetchStub>[0]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ lead: ["read", "update"], activity: ["read"] }),
      ...routes,
    });
    return (
      <StoryProviders>
        <div style={{ maxInlineSize: "34rem" }}>
          <LeadFocusPane id={lead.id} />
        </div>
      </StoryProviders>
    );
  };
}

export const Busy: Story = {
  render: pane({
    "GET /leads/l-1": () => jsonResponse(lead),
    "GET /lead-disqualify-reasons": () => jsonResponse({ data: [] }),
  }),
};

export const Loading: Story = {
  render: pane({ "GET /leads/l-1": () => new Promise(() => undefined) }),
};

export const ReadFailed: Story = {
  render: pane({
    "GET /leads/l-1": () =>
      jsonResponse({ title: "Unavailable", status: 503 }, 503),
  }),
};

export const BusyPhone: Story = {
  ...Busy,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
