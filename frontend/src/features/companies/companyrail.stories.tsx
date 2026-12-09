// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { company360 } from "../../testing/company.fixtures";
import { listsMe, shortlist } from "../../testing/lists.fixtures";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyRail } from "./companyrail";

// The record's details column: key facts, reach, the team, then More details.

const meta: Meta = {
  title: "Records/Company 360/Rail/Full rail",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type View = components["schemas"]["Company360"];
type Company = components["schemas"]["Company"];

const page = { has_more: false, next_cursor: null };

const company: Company = {
  id: "o-1",
  workspace_id: "w-1",
  display_name: "Brandt Automotive GmbH",
  legal_name: "Brandt Automotive GmbH",
  status: "customer",
  owner_id: "u-1",
  industry: "automotive",
  size_band: "51-200",
  linkedin_url: "https://linkedin.com/company/brandt",
  phone: "+49 89 1234567",
  email: "info@brandt.example",
  address: { city: "Munich", country: "DE" },
  domains: [
    {
      id: "dom-1",
      domain: "brandt.example",
      is_primary: true,
      source: "manual",
      captured_by: "human:u1",
    },
  ],
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const populated: View = {
  ...company360,
  as_of: "2026-06-01T09:00:00Z",
  company,
  sections_omitted: [],
  contacts: {
    data: [
      {
        contact_id: "p-1",
        attachable: true,
        full_name: "Dana Buyer",
        title: "Head of Fleet",
        deal_roles: [],
        consent: { marketing_email: "granted" },
        strength: {
          score: 71,
          bucket: "strong",
          factors: {
            recency: 0.9,
            frequency: 0.6,
            reciprocity: 0.8,
            direction: 0.8,
          },
        },
      },
    ],
    page,
  },
  health: {
    relationship: { rating: "good", reason: "Replying steadily." },
    commercial: {
      rating: "strong",
      reason: "Two open deals, neither stalled.",
    },
    payment: { rating: "good", reason: "Nothing overdue." },
    // The counts block under the three meters reads these four fields
    // straight off health, not off any other section, so Populated needs
    // all four or the block never renders at all.
    days_since_last_inbound: 3,
    reply_balance: 0.7,
    active_contacts: 4,
    open_commitments: 2,
  },
  tags: [{ id: "t-1", name: "Key account" }],
  projects: [
    {
      project_id: "pr-1",
      name: "Depot fit-out",
      key: "DEP-12",
      phase: "delivering",
      quiet: false,
      owner_name: "Mira Voss",
    },
  ],
  projects_page: page,
};

// Health and Contacts withheld, exactly the shape a role scoped away from
// them reads on any real workspace — no seeded demo account can reach this,
// so this story is the only place it renders.
const withheld: View = {
  ...company360,
  ...populated,
  health: undefined,
  contacts: undefined,
  sections_omitted: ["health", "contacts"],
};

function listsOn(list: GrantSpec["list"]) {
  return listsMe(true, [], { allow: { company: ["read", "update"], list } });
}

function Rail({
  view,
  row,
  me = meRoute({ company: ["read", "update"] }),
  onLists = [],
}: Readonly<{
  view?: View;
  row?: Company;
  me?: () => Response;
  onLists?: readonly unknown[];
}>) {
  installFetchStub({
    // Without a routed session useCan("company","update") fails closed
    // (useMe's no-authorization fallback) and no field would be editable.
    "GET /me": me,
    "GET /records/company/o-1/lists": () => jsonResponse({ data: onLists }),
    "GET /records/company/o-1/tags": () =>
      jsonResponse({
        data: (view?.tags ?? []).map((tag) => ({
          tag_id: tag.id,
          name: tag.name,
          archived: false,
          assigned_at: "2026-06-01T09:00:00Z",
        })),
        withheld: false,
      }),
    // Payment is the third health meter, sourced from usePaymentHealth off
    // this endpoint rather than off view.health. A no_connection reply
    // leaves payment undefined and the meter never draws, so every story in
    // this file needs a connected summary to show the full three-meter card.
    "GET /companies/o-1/finance-summary": () =>
      jsonResponse({
        company_id: "o-1",
        state: "connected",
        provider: "offline_demo",
        last_synced_at: "2026-08-10T06:00:00Z",
        net_invoiced: { amount_minor: 1_864_200, currency: "EUR" },
        open_balance: { amount_minor: 240_000, currency: "EUR" },
        overdue: { amount_minor: 89_000, currency: "EUR" },
        median_days_after_due: 4,
        recent_invoices: [],
      }),
    "GET /users": () =>
      jsonResponse({
        data: [{ id: "u-1", display_name: "Mira Voss" }],
        page,
      }),
    "GET /signals": () => jsonResponse({ data: [], page }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 340 }}>
        <CompanyRail
          company={row ?? view?.company ?? company}
          view={view}
          loading={false}
        />
      </div>
    </StoryProviders>
  );
}

export const Populated: Story = { render: () => <Rail view={populated} /> };

// On one Shortlist: its chip. Add to Shortlist is in the head's More menu.
export const OnAList: Story = {
  render: () => (
    <Rail
      view={populated}
      me={listsOn(["read", "create", "update"])}
      onLists={[shortlist]}
    />
  ),
};

export const OnAListPhone: Story = {
  ...OnAList,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// On no list: no Lists group.
export const OnNoList: Story = {
  render: () => <Rail view={populated} me={listsOn(["read"])} />,
};

// A partner's programme joins the key facts; the head's mark says Partner.
export const Partner: Story = {
  render: () => (
    <Rail
      view={{
        ...populated,
        company: {
          ...company,
          relationship_types: ["customer", "partner"],
          partner: {
            company_id: "o-1",
            partner_kinds: ["consulting"],
            cert_status: "certified",
            margin_tier: "tier2_20",
            relationship_stage: "activated",
            stage_label: "Activated",
            version: 2,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-06-01T00:00:00Z",
          },
        },
      }}
    />
  ),
};

// Nothing but a lifecycle: the editor's quick adds stand in for the reach.
export const Sparse: Story = {
  render: () => (
    <Rail
      row={{
        ...company,
        industry: undefined,
        size_band: undefined,
        phone: undefined,
        email: undefined,
        address: undefined,
        domains: [],
      }}
    />
  ),
};

export const SectionWithheld: Story = {
  render: () => <Rail view={withheld} />,
};

// The server refuses an archived account's 360 and lists, so the rail keeps
// the row's own sections and draws none that would read as failed.
export const Archived: Story = {
  render: () => (
    <Rail
      row={{ ...company, writable: false, archived_at: "2026-08-14T09:00:00Z" }}
    />
  ),
};
