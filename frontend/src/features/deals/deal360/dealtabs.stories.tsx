// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { within } from "storybook/test";
import type { components } from "../../../api/schema";
import { useRecordTimeline } from "../../../design-system/recordtimeline";
import type { DealTab } from "../../../lib/dealtab";
import { useDealCoverage } from "../../../lib/usedealcoverage";
import { DEAL_ID, legalDeal } from "../../../testing/legalreviews.fixtures";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../../testing/story-utils";
import { DealContactsTab } from "./dealcontactstab";
import { DealTabs } from "./dealtabs";

// The deal page's tab strip with Contacts open, as deals.detail mounts it: the
// strip and the tab body read the same coverage, so the count and the card agree.

type DealCoverage = components["schemas"]["DealCoverage"];
type RecordAssignment = components["schemas"]["RecordAssignment"];

const OWNER = "019f7e65-0000-7000-8000-0000000000c1";

const COVERAGE: DealCoverage = {
  deal_id: DEAL_ID,
  max_engaged_seats: 1,
  stakeholders: [
    {
      contact_id: "c1",
      contact_name: "Mai Trần",
      role: "champion",
      engaged: true,
      last_inbound_at: "2026-10-21T08:30:00Z",
      last_inbound_precision: "instant",
    },
    {
      contact_id: "c2",
      contact_name: "Jonas Weber",
      role: "economic_buyer",
      engaged: false,
    },
  ],
  our_side: [],
  risks: [],
  sections_omitted: [],
};

const SALES_OWNER: RecordAssignment = {
  id: "a-owner",
  record_type: "deal",
  record_id: DEAL_ID,
  subject_kind: "user",
  subject_id: OWNER,
  subject_name: "Lena Fischer",
  subject_inactive: false,
  role_id: "r-owner",
  role_key: "sales_owner",
  role_label: "Sales owner",
  role_active: true,
  version: 1,
  created_at: "2026-09-01T00:00:00Z",
  updated_at: "2026-09-01T00:00:00Z",
};

const CALL = {
  id: "a-1",
  kind: "call",
  subject: "Renewal check-in",
  occurred_at: "2026-10-11T12:00:00Z",
  is_done: true,
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-10-11T12:00:00Z",
  updated_at: "2026-10-11T12:00:00Z",
};

function ContactsOpen() {
  const [tab, setTab] = useState<DealTab>("contacts");
  const coverage = useDealCoverage(DEAL_ID, true);
  const thread = useRecordTimeline("deal", DEAL_ID);
  return (
    <>
      <DealTabs
        deal={legalDeal}
        legalReview={false}
        thread={thread}
        coverage={coverage}
        value={tab}
        onChange={setTab}
        onFocused={() => {}}
      />
      {tab === "contacts" && (
        <DealContactsTab deal={legalDeal} coverage={coverage} />
      )}
    </>
  );
}

const meta: Meta<typeof DealTabs> = {
  title: "Records/Deal 360/Tabs",
  component: DealTabs,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof DealTabs>;

/** Contacts open: the tab counts two seats, and the committee card names both. */
export const ContactsWithCommittee: Story = {
  render: () => {
    stubWithSession(
      {
        [`GET /deals/${DEAL_ID}/coverage`]: () => jsonResponse(COVERAGE),
        [`GET /records/deal/${DEAL_ID}/assignments`]: () =>
          jsonResponse({ data: [SALES_OWNER] }),
        "GET /users/names": () =>
          jsonResponse({ data: [{ id: OWNER, display_name: "Lena Fischer" }] }),
        "GET /relationships": () =>
          jsonResponse({ data: [], page: { next_cursor: null } }),
        "GET /activities": () =>
          jsonResponse({ data: [CALL], page: { has_more: false } }),
      },
      {
        deal: ["read", "update"],
        activity: ["read"],
        relationship: ["read", "create", "update"],
      },
    );
    return (
      <StoryProviders>
        <ContactsOpen />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the seats arrive with the coverage read
    await within(canvasElement).findByText("Jonas Weber");
  },
};

export const ContactsWithCommitteeDark: Story = {
  ...ContactsWithCommittee,
  globals: { theme: "dark" },
};
