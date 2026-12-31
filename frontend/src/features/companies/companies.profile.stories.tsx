// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyProfileTab } from "./companies.profile";

type Company = components["schemas"]["Company"];
type ProfileField = components["schemas"]["CompanyProfileField"];

const COMPANY = "01a04298-1971-7076-8076-8064da20fdff";

const company: Company = {
  writable: true,
  id: COMPANY,
  workspace_id: "01a04298-1971-7076-8076-8064da20fd01",
  display_name: "Brandt Automotive GmbH",
  legal_name: "Brandt Automotive GmbH",
  status: "customer",
  owner_id: "01a04298-1971-7076-8076-8064da20fd02",
  industry: "automotive",
  size_band: "51-200",
  domains: [
    {
      id: "dom-1",
      domain: "brandt.example",
      is_primary: true,
      source: "manual",
      captured_by: "human:u1",
    },
  ],
  description: "Fleet electrification pilot, renewing in Q3.",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

// The reads of the chapters under the profile and the facts.
const REST: RouteMap = {
  [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
    jsonResponse({ lanes: [] }),
  "GET /relationships": () =>
    jsonResponse({
      data: [],
      page: { has_more: false, next_cursor: null },
    }),
  [`GET /companies/${COMPANY}/hierarchy-rollup`]: () =>
    jsonResponse({
      root_id: COMPANY,
      scope: "tree",
      weighted_pipeline: { amount_minor: 0, currency: "EUR" },
      closed_won: { amount_minor: 0, currency: "EUR" },
      activity_count_30d: 0,
      aggregated_account_count: 1,
      restricted_excluded: [],
      computed_at: "2026-07-13T09:00:00Z",
      pipeline_state_at: "2026-07-13T09:00:00Z",
      closed_won_period: {
        grain: "quarter",
        label: "2026-Q3",
        start_at: "2026-07-01T00:00:00Z",
        end_at: "2026-10-01T00:00:00Z",
        anchor: "closed_at",
        chosen: false,
        previous: "2026-Q2",
        next: null,
      },
      activity_window: {
        start_at: "2026-07-13T09:00:00Z",
        end_at: "2026-07-13T09:00:00Z",
      },
      current_periods: {
        period_year: "2026",
        period_quarter: "2026-Q3",
        period_month: "2026-07",
      },
    }),
  "GET /installation/setup": () =>
    jsonResponse({
      complete: true,
      steps: [{ step: "ai_models", configured: true, blocking: true }],
    }),
  "GET /company-types": () => jsonResponse({ data: [] }),
  "GET /capture/counterparty-holds": () => jsonResponse({ data: [] }),
  [`GET /companies/${COMPANY}/dossier`]: () =>
    jsonResponse({
      company_id: COMPANY,
      generated_at: "2026-06-01T08:00:00Z",
      generated_by: "deterministic",
      sections: [],
    }),
  [`GET /companies/${COMPANY}/capture-triage`]: () =>
    jsonResponse({ company_id: COMPANY, domains: [] }),
};

function frame(
  company: Company,
  allow: Parameters<typeof meRoute>[0],
  fields: ProfileField[] = [],
  readFinished = false,
) {
  const routes: RouteMap = {
    ...REST,
    "GET /me": meRoute(allow),
    [`GET /companies/${COMPANY}/profile-fields`]: () =>
      jsonResponse({ data: fields }),
    [`GET /companies/${COMPANY}/facts`]: () => jsonResponse({ data: [] }),
    [`GET /companies/${COMPANY}/site-reads/latest`]: () =>
      readFinished
        ? jsonResponse({
            read_id: "read-profile",
            company_id: COMPANY,
            seed_url: "https://brandt.example",
            status: "done",
            status_detail: null,
            pages: [],
            skipped: [],
            proposal_ids: [],
            created_at: "2026-06-01T08:00:00Z",
          })
        : new Response(null, { status: 204 }),
  };
  installFetchStub(routes);
  return (
    <StoryProviders>
      <CompanyProfileTab
        active
        company={company}
        onOpenReceipt={() => undefined}
      />
    </StoryProviders>
  );
}

const WRITER = { company: ["read", "update"] } as const;

const meta: Meta<typeof CompanyProfileTab> = {
  title: "Records/Company 360/Profile tab",
  component: CompanyProfileTab,
};
export default meta;

type Story = StoryObj<typeof CompanyProfileTab>;

export const Editable: Story = { render: () => frame(company, WRITER) };

const OFFER: ProfileField = {
  id: "pf-offer",
  field: "offer_summary",
  value: "Charging systems for commercial electric fleets.",
  source: "site_read",
  captured_by: "agent:site-read",
  evidence_snippet:
    "We supply charging systems for commercial electric fleets.",
  source_url: "https://brandt.example/solutions",
  updated_at: "2026-06-01T08:00:00Z",
  version: 1,
};

export const DuplicateOfferDescription: Story = {
  render: () =>
    frame({ ...company, description: OFFER.value }, WRITER, [OFFER]),
};

export const DistinctDescription: Story = {
  render: () => frame(company, WRITER, [OFFER]),
};

export const EmptyFieldsAfterWebsiteRead: Story = {
  render: () => frame(company, WRITER, [OFFER], true),
};

/** The reason stands once on top, and every value stays readable. */
export const ReadOnlyBecauseArchived: Story = {
  render: () =>
    frame({ ...company, archived_at: "2026-07-15T00:00:00Z" }, WRITER),
};

export const ReadOnlyBecauseArchivedDark: Story = {
  globals: { theme: "dark" },
  render: () =>
    frame({ ...company, archived_at: "2026-07-15T00:00:00Z" }, WRITER),
};
