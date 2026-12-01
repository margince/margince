// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { company as typedCompany } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { CompanyScreen } from "./companies";
import { CompanyPage } from "./companies.page";
import { offerDomainContacts } from "./companycontacts/domaincontacts";
import { domainCandidates } from "./companycontacts/domaincontacts.fixtures";

// CompanyScreen reads through the api client on mount — fixtures mirror
// companies.test.tsx's `company`.
const meta: Meta = {
  title: "Records/Company 360/Page",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const company = {
  id: "o-1",
  display_name: "Brandt Automotive GmbH",
  industry: "Automotive",
  size_band: "201-500",
  domains: [{ domain: "brandt.example", is_primary: true }],
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  // The header states when the record was written, so the fixture carries the
  // date the contract requires of every company — omitted, the identity
  // line formats an unreadable date and the whole page renders as nothing.
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

// Confirmed profile fields (B5) and site-read facts (B6) — evidence-or-omit:
// each carries provenance + (optional) confidence + a grounding snippet.
const profileFields = [
  {
    field: "legal_name",
    value: "Brandt Automotive GmbH",
    source: "site_read",
    captured_by: "agent:capture",
    evidence_snippet: "Brandt Automotive GmbH, Stuttgart",
    source_url: "https://brandt.example/impressum",
    confidence: 0.95,
    updated_at: "2026-07-01T00:00:00Z",
  },
  {
    field: "value_proposition",
    value: "Fleet retrofits without downtime",
    source: "site_read",
    captured_by: "agent:capture",
    evidence_snippet: "We retrofit fleets without downtime",
    source_url: "https://brandt.example",
    confidence: 0.82,
    updated_at: "2026-07-01T00:00:00Z",
  },
];

const facts = [
  {
    category: "company",
    field: "founded_year",
    value: "1998",
    value_key: "founded_year:1998",
    source: "site_read",
    captured_by: "agent:capture",
    evidence_snippet: "Founded in 1998",
    source_url: "https://brandt.example/about",
    confidence: 0.9,
    updated_at: "2026-07-01T00:00:00Z",
  },
  {
    category: "offering",
    field: "service",
    value: "Fleet retrofits",
    value_key: "service:fleet-retrofits",
    source: "site_read",
    captured_by: "agent:capture",
    updated_at: "2026-07-01T00:00:00Z",
  },
  {
    category: "market",
    field: "served_industry",
    value: "Automotive OEMs",
    value_key: "served_industry:automotive-oems",
    source: "site_read",
    captured_by: "agent:capture",
    updated_at: "2026-07-01T00:00:00Z",
  },
];

// Every story below states its own ADDRESS. The company page reads its open
// tab off the route (useCompanyTab), so a story that left the hash alone would
// draw whichever tab the story before it happened to set.

// The composite read that now serves the whole page. An account with a warm
// contact, an open deal and an overdue task — the state the view was
// designed around, rather than an empty record that shows only chrome.
const emptyPage = { has_more: false, next_cursor: null };

const company360 = {
  as_of: "2026-07-13T09:00:00Z",
  company,
  sections_omitted: [],
  contacts: {
    data: [
      {
        contact_id: "p-1",
        attachable: true,
        full_name: "Dana Buyer",
        title: "Head of Fleet",
        primary_email: "dana@brandt.example",
        deal_roles: [{ deal_id: "d-1", role: "champion" }],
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
          last_interaction: "2026-07-10T09:00:00Z",
        },
      },
    ],
    page: emptyPage,
  },
  deals: {
    data: [
      {
        deal_id: "d-1",
        name: "Fleet retrofit 2026",
        status: "open",
        stage_name: "Proposal",
        amount: { amount_minor: 4_800_000, currency: "EUR" },
        stalled: false,
      },
    ],
    page: emptyPage,
    won_lifetime: { amount_minor: 12_000_000, currency: "EUR" },
    lost_count: 1,
  },
  strength: {
    score: 71,
    bucket: "strong",
    contact_count: 1,
    contributor_contact_id: "p-1",
    factors: { recency: 0.9, frequency: 0.6, reciprocity: 0.8, direction: 0.8 },
    last_interaction: "2026-07-10T09:00:00Z",
  },
  activities: { data: [], page: emptyPage },
  next_steps: {
    data: [
      {
        activity_id: "a-1",
        subject: "Send the renewal paperwork",
        due_at: "2026-07-01T09:00:00Z",
        overdue: true,
        linked_deal_id: "d-1",
      },
    ],
    page: emptyPage,
  },
  pending_approvals: { data: [], page: emptyPage },
  tags: [{ id: "t-1", workspace_id: "w-1", name: "Key account" }],
  since_last_visit: {
    baseline_at: "2026-07-10T09:00:00Z",
    new_activities: 2,
    deal_stage_moves: 1,
    pending_proposals: 0,
  },
};

// Who the invoices are addressed to. Carried on the 360 the Contacts tab
// already reads, so the billing panel stands beside the roster without a fetch
// of its own.
const billingContacts = [
  {
    relationship_id: "r-1",
    contact_id: "p-1",
    full_name: "Dana Buyer",
    role: "recipient",
    title: "Head of Fleet",
    email: "dana@brandt.example",
  },
];

// The Contacts tab's own list endpoint (CompanyContactsList) and its coverage
// band, distinct from the 360's capped roster: the tab answers "who do I write
// to next" over the whole account.
const companyContacts = [
  {
    contact_id: "p-1",
    full_name: "Dana Buyer",
    title: "Head of Fleet",
    engagement: "answered",
    strength: {
      score: 71,
      bucket: "strong",
      factors: {
        recency: 0.9,
        frequency: 0.6,
        reciprocity: 0.8,
        direction: 0.8,
      },
      last_interaction: "2026-07-10T09:00:00Z",
    },
    last_inbound_at: "2026-07-10T09:00:00Z",
    last_outbound_at: "2026-07-08T09:00:00Z",
  },
];

const coverage = {
  as_of: "2026-07-13T09:00:00Z",
  summary: {
    contacts_total: 1,
    waiting: 0,
    answered: 1,
    no_reply: 0,
    untried: 0,
    lapsed: 0,
  },
  deals: [],
  completeness: { committee_read: true },
};

const rollup = {
  root_id: "o-1",
  scope: "tree",
  weighted_pipeline: { amount_minor: 2_400_000, currency: "EUR" },
  closed_won: { amount_minor: 12_000_000, currency: "EUR" },
  activity_count_30d: 8,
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
};

const overviewRoutes = {
  "GET /companies/o-1": () => jsonResponse(company),
  "GET /companies/o-1/360": () => jsonResponse(company360),
  "GET /companies/o-1/hierarchy-rollup": () => jsonResponse(rollup),
  "GET /companies/o-1/brief": () =>
    jsonResponse({
      company_id: "o-1",
      generated_at: "2026-07-13T09:00:00Z",
      generated_by: "model",
      sentences: [
        {
          text: "Fleet retrofit 2026 has been in Proposal since June and has not moved.",
          evidence: [{ entity_type: "deal", entity_id: "d-1" }],
        },
        {
          text: "Dana Buyer replied on 10 July after the board meeting.",
          evidence: [{ entity_type: "activity", entity_id: "a-9" }],
        },
      ],
    }),
  "GET /activities": () => jsonResponse({ data: [] }),
  "GET /signals": () => jsonResponse({ data: [], page: emptyPage }),
  "GET /relationships": () => jsonResponse({ data: [], page: emptyPage }),
  "GET /records/company/o-1/context": () =>
    jsonResponse({
      anchor: { type: "company", id: "o-1" },
      sections: [],
    }),
};

// Populated 360: the firmographics/legal card and the facts card both carry
// site-read content, alongside the existing static firmographics dl.
export const CompanyOverview: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /companies/o-1/profile-fields": () =>
        jsonResponse({ data: profileFields }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: facts }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// Nothing read yet: the profile card states its honest empty note and the
// facts card renders nothing at all.
export const CompanyOverviewEmpty: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// A rep whose role cannot read deals: the deals card SAYS so rather than
// drawing the empty state a reader would take for "this account has none".
export const CompanyOverviewWithheldSection: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /companies/o-1/360": () =>
        jsonResponse({
          ...company360,
          deals: undefined,
          sections_omitted: ["deals"],
        }),
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// The Deals tab with BOTH its panels: what the account is under contract for,
// and the pipeline under it. The two-panel state is the one worth drawing —
// the work column carries no interval of its own, so this is where a reader
// can see that the tab body takes the record's own rhythm rather than letting
// the two panels meet at the border.
//
// The tab comes off the ADDRESS (useCompanyTab), so the story sets it the way
// a reader arriving on a link would rather than by pressing the strip.
export const CompanyDeals: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1/deals";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /companies/o-1/360": () =>
        jsonResponse({
          ...company360,
          // The contract slice is present only for a reader holding the
          // contract grant; without it the upper panel is not drawn at all and
          // the tab is back to a single card.
          state_strip: {
            account: {
              status: "customer",
              relationship_types: ["customer"],
            },
            contracts: {
              active_count: 2,
              priced_count: 2,
              annualized_value_minor_base: 9_600_000,
              base_currency: "EUR",
              nearest_renewal_on: "2027-01-31",
              cancellation_pending: false,
            },
          },
        }),
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// The Meetings tab inside the page, so the strip shows where it sits: after
// Deals & projects, before Tasks. The tab's own states are in
// companymeetings.stories.tsx.
export const CompanyMeetings: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1/meetings";
    installFetchStub({
      "GET /me": meRoute({ company: ["read"], activity: ["read"] }),
      ...overviewRoutes,
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// The Contacts tab: the roster a rep works from, and beneath it the billing
// panel. Who the invoices are addressed to is a fact about the account's
// contacts, so it is nameable here as well as under Finance — the same panel, fed
// from the 360 the tab already holds. The reader here holds the relationship
// grant, so the panel draws its Name/Change/Remove verbs.
//
// The tab comes off the ADDRESS (useCompanyTab), so the story sets it the way a
// reader arriving on a link would rather than by pressing the strip.
export const CompanyContacts: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1/contacts";
    installFetchStub({
      "GET /me": meRoute({
        company: ["read", "update"],
        relationship: ["create"],
      }),
      ...overviewRoutes,
      "GET /companies/o-1/360": () =>
        jsonResponse({ ...company360, billing_contacts: billingContacts }),
      "GET /companies/o-1/contacts": () =>
        jsonResponse({ data: companyContacts, page: emptyPage }),
      "GET /companies/o-1/coverage": () => jsonResponse(coverage),
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// A company just created from the list, whose domain matches contacts not
// linked to it: the page opens with them offered, nothing ticked.
export const CompanyAfterCreate: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({
        company: ["read", "update"],
        contact: ["read", "update"],
        relationship: ["read", "create"],
      }),
      ...overviewRoutes,
      "GET /companies/o-1/link-candidates": () =>
        jsonResponse({ data: domainCandidates, truncated: false }),
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    const client = storyQueryClient();
    offerDomainContacts(client, company);
    return (
      <StoryProviders client={client}>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// The Profile tab's reference panes, each naming itself in the record's own
// stack: relationships, the group roll-up, the research offer and the
// technical read. They are siblings rather than children of one "Data &
// tools" pane, so the column reads as one rhythm of titled panels instead of
// panels nested inside a panel.
export const CompanyProfile: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1/profile";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /companies/o-1/profile-fields": () =>
        jsonResponse({ data: profileFields }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: facts }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// The record's full history, opened from the header's overflow menu: the
// reading drawer, so a long audit trail scrolls under a title that stays put.
export const CompanyFullHistory: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /records/company/o-1/history": () =>
        jsonResponse({
          data: Array.from({ length: 14 }, (_, index) => ({
            id: `h${index}`,
            actor_type: "human",
            actor_id: "u1",
            actor_name: "Mira Voss",
            action: index === 13 ? "create" : "update",
            occurred_at: `2026-07-${String(index + 1).padStart(2, "0")}T10:00:00Z`,
            summary:
              index === 13
                ? "Created the record"
                : "Mira Voss updated the record",
          })),
          page: { next_cursor: null, has_more: false },
        }),
      "GET /field-history": () => jsonResponse(emptyPage),
      "GET /companies/o-1/profile-fields": () => jsonResponse({ data: [] }),
      "GET /companies/o-1/facts": () => jsonResponse({ data: [] }),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the full-history dialog opens from the record menu, which no prop opens
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await userEvent.click(await screen.findByTestId("company-full-history"));
    await screen.findByRole("dialog", {
      name: englishCopy["record.fullHistory"],
    });
  },
};

// An archived account: the server refuses its 360, so the page draws the row
// and no section reads as one that failed to load.
export const CompanyArchived: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
      "GET /companies/o-1": () =>
        jsonResponse({
          ...company,
          writable: false,
          archived_at: "2026-07-14T09:00:00Z",
        }),
      "GET /companies/o-1/360": () =>
        jsonResponse({ status: 404, code: "not_found" }, 404),
    });
    return (
      <StoryProviders>
        <CompanyScreen id="o-1" />
      </StoryProviders>
    );
  },
};

// The page while its 360 read is in flight: the head draws at once.
export const CompanyPageLoading: Story = {
  render: () => {
    globalThis.location.hash = "#/companies/o-1";
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }),
      ...overviewRoutes,
    });
    return (
      <StoryProviders>
        <CompanyPage
          company={typedCompany}
          loading
          failed={false}
          tab="overview"
          tabs={null}
          onTab={() => {}}
        />
      </StoryProviders>
    );
  },
};
