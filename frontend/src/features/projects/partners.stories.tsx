// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { en } from "../../i18n/en";
import { company } from "../../testing/company.fixtures";
import { READS_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { PartnersScreen, PartnerTab } from "./partners";

// PartnerTab treats a 204 from GET /companies/{id}/partner as "not a partner
// yet" (an empty state and setup form), never as an error. The NotYetPartner
// story exercises that branch directly via a 204 stub.
// PartnersScreen is the flat #/partners list read straight off GET /partners.
const meta: Meta = {
  title: "Records/Partners",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const partner = {
  company_id: "o-1",
  partner_role: "hosting",
  cert_status: "certified",
  margin_tier: "tier2_20",
  relationship_stage: "active",
  next_step: "Renew certification",
  next_step_due_at: "2026-08-01",
  served_segments: ["mid-market"],
  version: 3,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

export const NotYetPartner: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute(READS_RECORDS),
      "GET /companies/o-1/partner": () => new Response(null, { status: 204 }),
    });
    return (
      <StoryProviders>
        <PartnerTab company={company} />
      </StoryProviders>
    );
  },
};

// The commission entry this partner's tier produced. Without it the story
// documents only the empty ledger, which is the state a reader is least likely
// to be looking at the panel for.
const commission = {
  id: "c-1",
  deal_id: "d-1",
  partner_company_id: "o-1",
  status: "accrued",
  attribution_at_accrual: "sourced",
  margin_tier_at_accrual: "tier2_20",
  rate_bps: 2000,
  basis_amount_minor: 100000,
  currency: "EUR",
  amount_minor: 20000,
  captured_by: "human:x",
  version: 1,
  created_at: "2026-08-01T00:00:00Z",
  updated_at: "2026-08-01T00:00:00Z",
};

// The deal that commission was earned on, held by the CUSTOMER rather than by
// the partner — which is the fact the panel exists to show, and the one an
// empty story would document away.
const sourcedDeal = {
  id: "d-1",
  name: "Northgate rollout",
  company_id: "cust-1",
  partner_company_id: "o-1",
  partner_attribution: "sourced",
  amount_minor: 100000,
  currency: "EUR",
  status: "won",
  pipeline_id: "p-1",
  stage_id: "s-1",
  version: 1,
  created_at: "2026-08-01T00:00:00Z",
  updated_at: "2026-08-01T00:00:00Z",
};

const existingPartnerRoutes = {
  "GET /companies/o-1/partner": () => jsonResponse(partner),
  "GET /companies/cust-1": () =>
    jsonResponse({ id: "cust-1", display_name: "Northgate GmbH" }),
  "GET /deals": () =>
    jsonResponse({ data: [sourcedDeal], page: { has_more: false } }),
  "GET /deals/d-1": () => jsonResponse(sourcedDeal),
  "GET /commissions": () =>
    jsonResponse({ data: [commission], page: { has_more: false } }),
};

export const ExistingPartner: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        ...READS_RECORDS,
        company: ["read", "update"],
        partner: ["read", "update"],
      }),
      ...existingPartnerRoutes,
    });
    return (
      <StoryProviders>
        <PartnerTab company={company} />
      </StoryProviders>
    );
  },
};

// A role that may not change companies: the programme reads the same, and one
// sentence stands where Edit and End would.
export const ExistingPartnerReadOnly: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute(READS_RECORDS),
      ...existingPartnerRoutes,
    });
    return (
      <StoryProviders>
        <PartnerTab company={company} />
      </StoryProviders>
    );
  },
};

function onCompany(record: Partial<typeof company>) {
  installFetchStub({
    "GET /me": meRoute({
      ...READS_RECORDS,
      company: ["read", "update"],
      activity: ["read", "create"],
    }),
    ...existingPartnerRoutes,
  });
  return (
    <StoryProviders>
      <PartnerTab company={{ ...company, ...record }} />
    </StoryProviders>
  );
}

// A colleague's company: the verbs are left out, and one sentence says why.
export const ExistingPartnerViewOnly: Story = {
  render: () => onCompany({ writable: false }),
};

// Archived: the verbs stay, refused, since a restore frees them.
export const ExistingPartnerArchived: Story = {
  render: () => onCompany({ archived_at: "2026-06-02T08:00:00Z" }),
};

// A seat that reads partners but not their commercial terms. The tier arrives
// null with `masked_fields` naming it, and the row must still be there saying
// so — a detail grid missing the term reads as a partner who agreed no tier.
export const WithheldMarginTier: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute(READS_RECORDS),
      "GET /companies/o-1/partner": () =>
        jsonResponse({
          ...partner,
          margin_tier: null,
          masked_fields: ["margin_tier"],
        }),
      "GET /deals": () => jsonResponse({ data: [], page: { has_more: false } }),
      "GET /commissions": () =>
        jsonResponse({ data: [], page: { has_more: false } }),
    });
    return (
      <StoryProviders>
        <PartnerTab company={company} />
      </StoryProviders>
    );
  },
};

// The second partner's tier is withheld from this seat, so its cell says so.
export const PartnersList: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute(READS_RECORDS),
      "GET /partners": () =>
        jsonResponse({
          data: [
            partner,
            {
              ...partner,
              company_id: "o-2",
              margin_tier: null,
              masked_fields: ["margin_tier"],
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <PartnersScreen name={en["nav.partners"]} />
      </StoryProviders>
    );
  },
};

/** At 390px line one ends in the stage; under it the kinds as words and the certification. */
export const PartnersListPhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    installFetchStub({
      "GET /me": meRoute(READS_RECORDS),
      "GET /partners": () =>
        jsonResponse({
          data: [
            {
              ...partner,
              partner_kinds: ["hosting", "referral"],
              stage_label: "Live",
            },
            {
              ...partner,
              company_id: "o-2",
              partner_kinds: [],
              cert_status: "applied",
              stage_label: "Research",
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      "GET /records/references": () =>
        jsonResponse({
          data: [
            { id: "o-1", name: "Nordlicht Hosting GmbH", archived: false },
            { id: "o-2", name: "Fjord Analytics", archived: false },
          ],
        }),
    });
    return (
      <StoryProviders>
        <PartnersScreen name={en["nav.partners"]} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the phone rows draw after the list read answers.
    const canvas = within(canvasElement);
    await canvas.findByText("Nordlicht Hosting GmbH");
    await canvas.findByText("Fjord Analytics");
  },
};
