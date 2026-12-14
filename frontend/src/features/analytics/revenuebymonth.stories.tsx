// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { RevenueByMonth } from "./revenuebymonth";

type Report = components["schemas"]["RevenueByMonth"];
const months = Array.from(
  { length: 12 },
  (_, month) => `2026-${String(month + 1).padStart(2, "0")}-01`,
);
const report: Report = {
  base_currency: "EUR",
  months,
  rows: [
    {
      deal_id: "deal-1",
      name: "Three-year service contract",
      status: "won",
      close_date_used: false,
      amounts: months.map(() => 1000000),
    },
    {
      deal_id: "deal-2",
      name: "Delivery milestones",
      status: "open",
      close_date_used: true,
      amounts: months.map((_, index) =>
        [0, 3, 6].includes(index) ? 500000 : 0,
      ),
    },
  ],
  totals: months.map((_, index) =>
    [0, 3, 6].includes(index) ? 1500000 : 1000000,
  ),
  cannot_spread: [
    {
      deal_id: "deal-3",
      name: "Estimate without products",
      status: "open",
      close_date_used: false,
      amounts: [],
      amount_minor: 3000000,
      reason: "no_lines",
    },
  ],
};
function Example({
  empty = false,
  failed = false,
}: Readonly<{ empty?: boolean; failed?: boolean }>) {
  installFetchStub({
    "GET /me": meRoute({ forecast: ["read"], deal: ["read"] }),
    "GET /forecast/revenue-by-month": () =>
      failed
        ? jsonResponse(
            { code: "service_unavailable", title: "Unavailable" },
            503,
          )
        : jsonResponse(
            empty
              ? {
                  ...report,
                  rows: [],
                  totals: months.map(() => 0),
                  cannot_spread: [],
                }
              : report,
          ),
  });
  return (
    <StoryProviders>
      <RevenueByMonth />
    </StoryProviders>
  );
}
const meta: Meta = {
  title: "Records/Reports/Revenue by month",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;
const open: Story["play"] = async ({ canvasElement }) => {
  // state: The report reads only after the reader opens its section.
  await userEvent.click(
    within(canvasElement).getByText(englishCopy["revenue.title"]),
  );
};
export const BillingMonths: Story = { render: () => <Example />, play: open };
export const Empty: Story = { render: () => <Example empty />, play: open };
export const ReadFailed: Story = {
  render: () => <Example failed />,
  play: open,
};
