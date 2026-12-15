// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { company, company360 } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyFocus } from "./companyfocus";

// The account's Focus card: the worst rating or the dormancy rung with its
// reason, the step with its verbs, and the four signals.

type Company360 = components["schemas"]["Company360"];

const meta = {
  title: "Records/Company 360/Focus card",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

const connected = {
  company_id: company.id,
  state: "connected",
  last_synced_at: "2026-08-13T06:00:00Z",
  net_invoiced: { amount_minor: 13_490_000, currency: "EUR" },
  overdue: { amount_minor: 0, currency: "EUR" },
};

const customer: Company360 = {
  ...company360,
  as_of: "2026-08-13T09:00:00Z",
  state_strip: {
    account: { status: "customer", relationship_types: ["customer"] },
    commercial: {
      open_count: 1,
      stalled_count: 0,
      priced_count: 1,
      converted_count: 0,
      open_pipeline_minor_base: 18_500_000,
      base_currency: "EUR",
      next_close_on: "2026-09-30",
    },
  },
  health: {
    relationship: {
      rating: "at_risk",
      reason: "No reply from them and no meeting since 29 Jun (45 days).",
    },
    commercial: {
      rating: "strong",
      reason: "1 open deal, not stalled.",
      reason_code: "deals_none_stalled",
      reason_params: { count: 1 },
    },
  },
  last_contact: {
    at: "2026-06-29T09:00:00Z",
    kind: "email",
    activity_id: "a-1",
    occurred_precision: "instant",
  },
};

function render(
  read: Company360,
  finance: Readonly<{ status?: number; body: unknown }> = { body: connected },
  statement?: string,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"], activity: ["read", "create"] }),
      [`GET /companies/${company.id}/finance-summary`]: () =>
        jsonResponse(finance.body, finance.status),
    });
    return (
      <StoryProviders>
        <CompanyFocus
          view={read}
          loading={false}
          failed={false}
          onOpenTab={() => undefined}
          onOpenTasks={() => undefined}
          statement={statement}
        />
      </StoryProviders>
    );
  };
}

// The worst rating heads the card with its reason, and the signal it was read
// from is lit.
export const AtRisk: Story = { render: render(customer) };

// Money past due is a step of its own, with the way to the Finance tab.
export const OverdueInvoice: Story = {
  render: render(customer, {
    body: {
      ...connected,
      overdue: { amount_minor: 116_936, currency: "EUR" },
      overdue_count: 1,
      oldest_overdue_days: 3,
      dunning_level: 1,
    },
  }),
  play: async ({ canvasElement }) => {
    // state: the overdue invoice arrives from the stubbed finance read
    const canvas = within(canvasElement);
    await canvas.findByRole("button", { name: en["co.focus.openFinance"] });
  },
};

// A reader whose row scope stops short of the account's money reads "Not
// shown", never a failed load. The reason stands in place of every verb.
export const FinanceWithheldReadOnly: Story = {
  render: render(
    customer,
    {
      status: 404,
      body: { code: "not_found", title: "Not Found", status: 404 },
    },
    "You cannot edit this company. Ask its owner to hand it over.",
  ),
  play: async ({ canvasElement }) => {
    // state: the refusal arrives from the stubbed finance read
    const canvas = within(canvasElement);
    await canvas.findByText(en["record.notShown"]);
    await expect(canvas.queryByText(en["co.strip.fin.error"])).toBeNull();
  },
};

// An account added days ago with nothing on it is new, not inactive.
export const NewAccount: Story = {
  render: render({
    ...company360,
    as_of: "2026-08-13T09:00:00Z",
    company: { ...company, created_at: "2026-08-08T09:00:00Z" },
    state_strip: {
      account: { status: "target", relationship_types: [] },
      dormancy: {
        rung: "new",
        silent_days: 0,
        no_activity: true,
        ladder_days: [30, 60, 90],
      },
    },
  }),
  play: async ({ canvasElement }) => {
    // state: the status heading waits on the stubbed reads behind the card
    const status = await within(canvasElement).findByRole("heading", {
      level: 2,
    });
    await expect(status.textContent).toContain(en["co.verdict.new"]);
  },
};

// While the 360 is read the card holds its place and no word.
export const Loading: Story = {
  render: () => (
    <StoryProviders>
      <CompanyFocus
        loading
        failed={false}
        onOpenTab={() => undefined}
        onOpenTasks={() => undefined}
      />
    </StoryProviders>
  ),
};

export const AtRiskPhone: Story = {
  render: render(customer),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
