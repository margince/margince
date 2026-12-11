// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealPanel } from "./worklist.pane.deal";

type Deal = components["schemas"]["Deal"];

// The deal a worklist row is about. A withheld amount, its currency alone
// included, says so instead of reading as a deal with no amount.
const meta: Meta = {
  title: "Shell/Home/Worklist deal pane",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const deal: Deal = {
  id: "d-1",
  name: "Fleet retrofit",
  pipeline_id: "p-1",
  stage_id: "s-1",
  status: "open",
  amount_minor: 4_800_000,
  currency: "EUR",
  expected_close_date: "2026-12-18",
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
};

function pane(shown: Deal) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /deals/d-1": () => jsonResponse(shown),
      "GET /pipelines": () =>
        jsonResponse({
          data: [
            {
              id: "p-1",
              name: "Sales",
              is_default: true,
              stages: [
                { id: "s-1", name: "Proposal", semantic: "open", position: 1 },
              ],
            },
          ],
        }),
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 360 }}>
          <DealPanel id="d-1" />
        </div>
      </StoryProviders>
    );
  };
}

export const Priced: Story = { render: pane(deal) };

export const CurrencyWithheld: Story = {
  render: pane({ ...deal, currency: null, masked_fields: ["currency"] }),
};

export const CurrencyWithheldDark: Story = {
  render: pane({ ...deal, currency: null, masked_fields: ["currency"] }),
  globals: { theme: "dark" },
};
