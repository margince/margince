// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { type Locale, translate } from "../../i18n";
import { buyerReview } from "../../testing/leadreview.fixture";
import { UNNARROWED_LIST_QUERY } from "../../testing/listquery.fixture";
import { WRITES_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { Lead } from "./leadpresentation";
import { LeadBoard } from "./leadpresentation.board";

// A German board. A built-in origin reads in the reader's language, not as the
// stored English label. A column holding one lead counts it in the singular.
const meta: Meta = {
  title: "Records/Leads/Board cards",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  company_name: "Nordwind Logistik",
  status: "new" as const,
  score: 82,
  origin: "event",
  origin_label: "Event",
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const rows = [
  lead,
  {
    ...lead,
    id: "l-2",
    full_name: "Petra Vogel",
    company_name: "Südwind AG",
    status: "contacted" as const,
    score: 54,
  },
  {
    ...lead,
    id: "l-3",
    full_name: "Mara Lindqvist",
    company_name: "Ostsee Fracht",
    status: "contacted" as const,
    score: 47,
  },
];

const eventOrigin = {
  id: "00000000-0000-4000-8000-0000000000e1",
  key: "event",
  label: "Event",
  label_key: "leadOrigins.builtin.event",
  intent: "inbound",
  sort_order: 1,
  active: true,
  system: true,
  lead_count: 3,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

function board(locale: Locale, shown: Lead[]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(
        shown.some((row) => row.suggest_deal)
          ? WRITES_RECORDS
          : { lead: ["read"] },
      ),
      "GET /lead-origins": () => jsonResponse({ data: [eventOrigin] }),
      "POST /reports/leads-by-status": () =>
        jsonResponse({ rows: [{ status: "promoted", leads: 2 }] }),
    });
    return (
      <StoryProviders locale={locale}>
        <LeadBoard
          query={UNNARROWED_LIST_QUERY}
          rows={shown}
          onMoved={() => undefined}
          hasMore={false}
          loadMore={() => undefined}
        />
      </StoryProviders>
    );
  };
}

export const OriginAndCountInGerman: Story = {
  render: board("de", rows),
  play: async ({ canvasElement }) => {
    // state: the origins arrive from the stubbed read
    const fresh = await within(canvasElement).findByRole("region", {
      name: translate("de", "lead.statusNew"),
    });
    await within(fresh).findByText(
      translate("de", "leadOrigins.builtin.event"),
    );
  },
};

// The score is a neutral count badge whatever its height, so a high and a low
// score differ only in the figure. The company is a caption under the name.
const scored = [
  { ...lead, score: 94 },
  { ...lead, id: "l-4", full_name: "Lea Brandt", score: 6 },
  { ...lead, id: "l-5", full_name: "Ole Hansen", company_name: "" },
];

export const Buyer: Story = {
  render: board("en", [{ ...lead, ...buyerReview }]),
};
export const ScoresAndCompanies: Story = { render: board("en", scored) };

export const ScoresAndCompaniesDark: Story = {
  render: board("en", scored),
  globals: { theme: "dark" },
};

export const WaitingInTheNewStage: Story = {
  render: board("en", [{ ...lead, assessment_status: "waiting" }]),
};
