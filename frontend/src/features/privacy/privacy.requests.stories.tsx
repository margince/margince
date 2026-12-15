// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { Panel } from "../../design-system/panel";
import { en as englishCopy } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  jsonResponse,
  type RouteMap,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import {
  type DataSubjectRequest,
  DsrDetail,
  DsrTable,
} from "./privacy.requests";

// One subject request, as the queue's table row and as the drawer it opens.

// A fixed clock, after every overdue deadline below and before the far one.
const NOW = Date.parse("2026-09-01T00:00:00Z");

const ASSIGNED: DataSubjectRequest = {
  id: "d1",
  kind: "erasure",
  subject_ref: "00000000-0000-4000-8000-0000000000c1",
  subject_label: "Lena Hoffmann",
  subject_kind: "contact",
  status: "in_progress",
  assignee_id: "u-1",
  due_at: "2026-08-01T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  subject_erased: false,
  resolution_removed: false,
  created_at: "2026-07-01T00:00:00Z",
  updated_at: "2026-07-01T00:00:00Z",
};

const EXTERNAL: DataSubjectRequest = {
  id: "d2",
  kind: "access",
  subject_ref: "partner-reference-0042@acme.test",
  subject_label: null,
  subject_kind: null,
  status: "open",
  due_at: "2099-10-01T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  subject_erased: false,
  resolution_removed: false,
  created_at: "2026-08-01T00:00:00Z",
  updated_at: "2026-08-01T00:00:00Z",
};

const CLOSED: DataSubjectRequest = {
  proof: {
    request_number: "DSR-2026-0003",
    received_at: "2026-07-20T00:00:00Z",
    request_kind: "rectify",
    identity_check: "confirm_link",
    result: "fulfilled",
    answered_at: "2026-08-12T10:00:00Z",
    keep_until: "2030-01-01T00:00:00Z",
    requester_email: "subject@demo.test",
    erased_counts: {},
    erased_uncounted: [],
    erased_counts_known: true,
    completed_by_type: "human",
    completed_by_id: "00000000-0000-4000-8000-000000000001",
  },
  id: "d3",
  kind: "rectify",
  subject_ref: "00000000-0000-4000-8000-0000000000c3",
  subject_label: null,
  subject_kind: null,
  status: "fulfilled",
  resolution: "Corrected the postal address on 12 August",
  due_at: "2026-08-20T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  subject_erased: false,
  resolution_removed: false,
  created_at: "2026-07-20T00:00:00Z",
  updated_at: "2026-07-20T00:00:00Z",
};

const WORKS: GrantSpec = { privacy_request: ["read", "update"] };

const SEATS: RouteMap = {
  "GET /users/names": () =>
    jsonResponse({ data: [{ id: "u-1", display_name: "Anna Weber" }] }),
  "GET /users": () =>
    jsonResponse({
      data: [
        {
          id: "u-1",
          email: "anna@margince.test",
          display_name: "Anna Weber",
          status: "active",
          is_agent: false,
        },
      ],
      page: { next_cursor: null, has_more: false },
    }),
};

function table(rows: DataSubjectRequest[]) {
  return () => {
    stubWithSession(SEATS, WORKS);
    return (
      <StoryProviders>
        <Panel title="Privacy requests">
          <DsrTable rows={rows} nowMs={NOW} onOpen={() => {}} />
        </Panel>
      </StoryProviders>
    );
  };
}

function drawer(dsr: DataSubjectRequest, allow: GrantSpec = WORKS) {
  return () => {
    stubWithSession(SEATS, allow);
    return (
      <StoryProviders>
        <DsrDetail
          dsr={dsr}
          titleId="dsr-title"
          nowMs={NOW}
          onClose={() => {}}
          onFulfilErasure={() => {}}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof DsrDetail> = {
  title: "Settings/Compliance/Privacy and retention/Subject request",
  component: DsrDetail,
};
export default meta;

type Story = StoryObj<typeof DsrDetail>;

// A case an erasure retired: its subject and answer are placeholders.
const RETIRED: DataSubjectRequest = {
  id: "d4",
  kind: "access",
  subject_ref: "erased+d4",
  subject_erased: true,
  status: "fulfilled",
  resolution: "erased",
  resolution_removed: true,
  due_at: "2026-07-12T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

export const Rows: Story = {
  render: table([ASSIGNED, EXTERNAL, CLOSED, RETIRED]),
};

export const RowsPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: table([ASSIGNED, EXTERNAL, CLOSED]),
};

/** An overdue erasure in progress: its holder can be handed back to nobody. */
export const Working: Story = { render: drawer(ASSIGNED) };

/** A lead subject links to the lead, never to a contact of the same id. */
export const LeadSubject: Story = {
  render: drawer({
    ...ASSIGNED,
    subject_ref: "00000000-0000-4000-8000-0000000000d4",
    subject_label: "Jonas Berg",
    subject_kind: "lead",
  }),
};

/** A request the reader may read but not work: facts only, no verbs. */
export const ReadOnly: Story = {
  render: drawer(ASSIGNED, { privacy_request: ["read"] }),
};

/** Closed, with its answer kept. */
export const Closed: Story = { render: drawer(CLOSED) };

export const Retired: Story = { render: drawer(RETIRED) };

export const WorkingPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: drawer(EXTERNAL),
};

export const WorkingDark: Story = {
  globals: { theme: "dark" },
  render: drawer(ASSIGNED),
};

/** A close with a requester address that is not one, refused on its field. */
export const RequesterEmailRefused: Story = {
  render: drawer({ ...EXTERNAL, identity_verified: true }),
  play: async () => {
    // state: the refusal follows an address the reader types and sends.
    const page = within(document.body);
    await userEvent.type(
      await page.findByRole("textbox", { name: "Resolution" }),
      "Sent the export.",
    );
    await userEvent.type(
      page.getByRole("textbox", {
        name: englishCopy["privacy.requesterEmail"],
      }),
      "not-an-email",
    );
    await userEvent.click(page.getByRole("button", { name: "Fulfill" }));
    await page.findByText(
      "Enter a full address for Requester’s email address, like name@company.com.",
    );
  },
};
