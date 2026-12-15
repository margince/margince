// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import type { HomeDeals } from "../../lib/homedeals";
import {
  customerPayments,
  noCustomerPayments,
} from "../../testing/customerpayments.fixtures";
import { homeDeals } from "../../testing/home.fixtures";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import {
  useNoticesSection,
  useOvernightSection,
  usePaymentsSection,
} from "./home.rightsections";
import "./brief.css";
import "./home.css";

// The right column's paper sections, each omitted when it has nothing to say.
function RightColumn({ data }: Readonly<{ data: HomeDeals }>) {
  const sections = [
    usePaymentsSection(),
    useOvernightSection(),
    useNoticesSection(data),
  ];
  return (
    <div
      style={{ display: "grid", gap: "var(--space-8)", maxInlineSize: "22rem" }}
    >
      {sections}
    </div>
  );
}

const meta: Meta<typeof RightColumn> = {
  title: "Shell/Home/Right column sections",
  component: RightColumn,
};
export default meta;
type Story = StoryObj<typeof RightColumn>;

const issues: HomeDeals["system"]["issues"] = [
  {
    id: "i1",
    kind: "capture",
    title: "sales@acme.example",
    occurrences: 3,
    fix: { screen: "capture_settings" },
  },
  {
    id: "i2",
    kind: "automation",
    title: "Follow up after a demo",
    occurrences: 1,
    fix: { screen: "automation" },
  },
  {
    id: "i3",
    kind: "ai_work",
    occurrences: 50,
    fix: { screen: "ai_activity" },
  },
];

const doneDeal = (n: number, name: string) => ({
  deal_id: `01a00000-0000-7000-8000-0000000003${10 + n}`,
  deal_name: name,
  version: 7,
  audit_log_ids: [],
  kinds: ["stage_move" as const],
  latest_at: "2026-09-13T07:15:00Z",
  receipts: [],
  unloaded: 0,
});

function done(deals: ReturnType<typeof doneDeal>[]) {
  return {
    as_of: "2026-09-13T08:00:00Z",
    since: "2026-09-12T08:00:00Z",
    base_currency: "EUR",
    deals_total: deals.length,
    truncated: false,
    deals,
    maintenance: { count: deals.length > 0 ? 4 : 0, is_floor: false },
    sources_unavailable: [],
  };
}

function busy(): HomeDeals {
  stubWithSession(
    {
      "GET /finance/customer-payments": () => jsonResponse(customerPayments()),
      "GET /home/done": () =>
        jsonResponse(
          done([
            doneDeal(1, "Acme ERP implementation"),
            doneDeal(2, "Nordlicht warehouse system"),
          ]),
        ),
    },
    { finance: ["read"], company: ["read"], deal: ["read", "update"] },
  );
  return homeDeals([], [], {
    system: { visible: true, state: { state: "loaded" }, issues },
  });
}

function empty(): HomeDeals {
  stubWithSession(
    {
      "GET /finance/customer-payments": () => jsonResponse(noCustomerPayments),
      "GET /home/done": () => jsonResponse(done([])),
    },
    { finance: ["read"], company: ["read"], deal: ["read"] },
  );
  return homeDeals();
}

const render =
  (data: () => HomeDeals): Story["render"] =>
  () => {
    const deals = data();
    return (
      <StoryProviders>
        <RightColumn data={deals} />
      </StoryProviders>
    );
  };

export const Busy: Story = { render: render(busy) };

export const Empty: Story = {
  render: render(empty),
  play: async ({ canvasElement }) => {
    // state: a column with nothing to say draws no section, and no heading shows after the reads answer
    const canvas = within(canvasElement);
    await waitFor(() =>
      expect(canvas.queryAllByRole("heading")).toHaveLength(0),
    );
  },
};

export const Phone: Story = {
  ...Busy,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const Dark: Story = { ...Busy, globals: { theme: "dark" } };
