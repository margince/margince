// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../../i18n/en";
import { deal } from "../../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { BillingAsk } from "./billingask";
import { ConfirmAdvanceModal } from "./confirmadvance";

function Example({
  opened = false,
  lines = false,
  rounding = false,
  unpriced = false,
}: Readonly<{
  opened?: boolean;
  lines?: boolean;
  rounding?: boolean;
  unpriced?: boolean;
}>) {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"], activity: ["read"] }),
    "GET /deals/deal-1/documents": () =>
      jsonResponse({
        data: opened
          ? [
              {
                attachment: {
                  id: "offer",
                  category: "offer",
                  entity_type: "deal",
                  entity_id: "deal-1",
                  filename: "Proposal.pdf",
                },
              },
            ]
          : [],
      }),
    "GET /attachments/offer/extraction": () =>
      jsonResponse({
        question: "deal_facts",
        status: "done",
        fields: [
          { field: "billing_model", value: "recurring" },
          { field: "billing_months", value: "12" },
          { field: "work_starts_on", value: "2027-05-01" },
        ],
      }),
    "GET /deals/deal-1": () =>
      jsonResponse({
        id: "deal-1",
        name: "Service",
        currency: "EUR",
        amount_minor: unpriced ? null : rounding ? 100 : 360000,
        work_starts_on: null,
        project_id: null,
      }),
    "GET /deals/deal-1/lines": () =>
      jsonResponse({
        lines: lines ? [{ id: "line-1" }] : [],
        money_withheld: false,
      }),
    "GET /deals/deal-1/win-billing-preview": (_body, url) => {
      const monthly =
        rounding &&
        url.searchParams.get("billing_model") === "recurring" &&
        url.searchParams.get("months") === "3";
      return jsonResponse({
        currency: "EUR",
        unit_price_minor: monthly ? 33 : rounding ? 100 : 360000,
        contract_total_minor: monthly ? 99 : rounding ? 100 : 360000,
        difference_minor: monthly ? -1 : 0,
      });
    },
    "GET /deals/deal-1/win-evidence": () =>
      jsonResponse({ has_signed_contract: true }),
    "GET /activities": () =>
      jsonResponse({ data: [], page: { has_more: false } }),
  });
  if (opened)
    return (
      <StoryProviders>
        <BillingAsk
          disabled={false}
          reader="reader"
          deal={deal("deal-1", "Service", { version: 3, amount_minor: 360000 })}
          stage={{
            id: "offer",
            name: "Offer",
            semantic: "open",
            position: 1,
            pipeline_id: "pipeline",
            win_probability: 70,
            asks_for_billing: true,
          }}
        />
      </StoryProviders>
    );
  return (
    <StoryProviders>
      <ConfirmAdvanceModal
        pending={{
          dealId: "deal-1",
          version: 3,
          toStage: {
            id: "won",
            name: "Won",
            position: 2,
            semantic: "won",
            pipeline_id: "pipeline",
            win_probability: 100,
          },
        }}
        onClose={() => {}}
        onConfirm={async () => undefined}
      />
    </StoryProviders>
  );
}
const meta: Meta = {
  title: "Patterns/Deal win billing",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;
export const OpenedWithProposal: Story = {
  render: () => <Example opened />,
  play: async ({ canvasElement }) => {
    // state: Opening a deal shows the draft and leaves the seller in control.
    await within(canvasElement).findByDisplayValue("12");
  },
};
export const WithoutLines: Story = { render: () => <Example /> };
export const WithLines: Story = { render: () => <Example lines /> };
export const RoundedTotal: Story = {
  render: () => <Example rounding />,
  play: async () => {
    // state: The rounding notice follows the reader's choice of a monthly term.
    const canvas = within(document.body);
    await userEvent.click(
      await canvas.findByRole("combobox", {
        name: englishCopy["deals.winBillingModel"],
      }),
    );
    await userEvent.click(
      within(document.body).getByRole("option", {
        name: englishCopy["deals.winBillingMonthly"],
      }),
    );
    const months = await canvas.findByRole("spinbutton", {
      name: englishCopy["deals.winBillingMonths"],
    });
    await userEvent.clear(months);
    await userEvent.type(months, "3");
  },
};

export const MissingContractTotal: Story = {
  render: () => <Example unpriced />,
};
