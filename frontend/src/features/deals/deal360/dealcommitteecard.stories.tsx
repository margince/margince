// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { within } from "storybook/test";
import type { components } from "../../../api/schema";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../../testing/story-utils";
import { DealCommitteeCard } from "./dealcommitteecard";

// The committee card as the deal Overview mounts it. Our team comes from the
// deal's responsibilities and their team from the coverage read. A gap carries
// the verb that seats a stakeholder for it.

type DealCoverage = components["schemas"]["DealCoverage"];
type RecordAssignment = components["schemas"]["RecordAssignment"];

const DEAL = "01a03000-0000-7000-8000-00000000d001";
const OWNER = "01a03000-0000-7000-8000-00000000c001";

const meta: Meta<typeof DealCommitteeCard> = {
  title: "Records/Deal 360/Committee card",
  component: DealCommitteeCard,
};
export default meta;

type Story = StoryObj<typeof DealCommitteeCard>;

function held(subject: string, name: string, role: string): RecordAssignment {
  return {
    id: `a-${subject}`,
    record_type: "deal",
    record_id: DEAL,
    subject_kind: "user",
    subject_id: subject,
    subject_name: name,
    subject_inactive: false,
    role_id: `r-${subject}`,
    role_key: role.toLowerCase().replaceAll(" ", "_"),
    role_label: role,
    role_active: true,
    version: 1,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
  };
}

const TEAM = [
  held(OWNER, "Lena Fischer", "Sales owner"),
  held("u2", "Tomás Reyes", "Delivery owner"),
  held("u3", "Ana Lima", "Solution engineer"),
  held("u4", "Kai Brandt", "Legal counsel"),
];

const champion: DealCoverage["stakeholders"][number] = {
  contact_id: "c1",
  contact_name: "Mai Trần",
  role: "champion",
  engaged: true,
  last_inbound_at: "2026-10-21T08:30:00Z",
  last_inbound_precision: "instant",
};

function view(over: Partial<DealCoverage>): DealCoverage {
  return {
    deal_id: DEAL,
    max_engaged_seats: 1,
    stakeholders: [champion],
    our_side: [],
    risks: [],
    sections_omitted: [],
    ...over,
  };
}

function Card({
  coverage,
  width,
  team = TEAM,
  edges = [],
}: Readonly<{
  coverage: DealCoverage;
  width?: number;
  team?: RecordAssignment[];
  edges?: object[];
}>): ReactNode {
  stubWithSession(
    {
      "GET /users/names": () =>
        jsonResponse({ data: [{ id: OWNER, display_name: "Lena Fischer" }] }),
      [`GET /records/deal/${DEAL}/assignments`]: () =>
        jsonResponse({ data: team }),
      "GET /relationships": () =>
        jsonResponse({ data: edges, page: { next_cursor: null } }),
    },
    { relationship: ["read", "create", "update"] },
  );
  return (
    <StoryProviders>
      <div
        style={width ? { inlineSize: width } : { padding: "var(--padCard)" }}
      >
        <DealCommitteeCard
          canWrite
          dealId={DEAL}
          ownerId={OWNER}
          coverage={coverage}
          withheld={false}
          pending={false}
          roleLabel={(role) => role.replaceAll("_", " ")}
        />
      </div>
    </StoryProviders>
  );
}

// One column of the deal overview at a 1440px window.
const WIDE_COLUMN = 520;
const PHONE = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
const WIDE = { tags: ["uat-wide"] };

const oneStakeholder = view({
  risks: [
    { kind: "single_threaded_theirs", summary: "one thread" },
    {
      kind: "single_threaded_ours",
      summary: "one colleague carries almost all the contact",
      user_ids: ["u3"],
    },
  ],
});

/** One stakeholder and four colleagues, one of whom handles most exchanges. */
export const OneStakeholderSeveralColleaguesPhone: Story = {
  ...PHONE,
  render: () => <Card coverage={oneStakeholder} />,
  play: async ({ canvasElement }) => {
    // state: our team arrives from the assignments read
    await within(canvasElement).findByText("Kai Brandt");
  },
};

export const OneStakeholderSeveralColleaguesWide: Story = {
  ...WIDE,
  render: () => <Card coverage={oneStakeholder} width={WIDE_COLUMN} />,
  play: async ({ canvasElement }) => {
    // state: our team arrives from the assignments read
    await within(canvasElement).findByText("Kai Brandt");
  },
};

const aGap = view({
  stakeholders: [{ ...champion, role: "user", engaged: false }],
  risks: [{ kind: "coverage_gap", summary: "no engaged champion" }],
});

export const AGapPhone: Story = {
  name: "Add a missing stakeholder from the plus or its label on a phone",
  ...PHONE,
  render: () => <Card coverage={aGap} />,
  play: async ({ canvasElement }) => {
    // state: our team arrives from the assignments read
    await within(canvasElement).findByText("Lena Fischer");
  },
};

export const AGapWide: Story = {
  ...WIDE,
  render: () => <Card coverage={aGap} width={WIDE_COLUMN} />,
  play: async ({ canvasElement }) => {
    // state: our team arrives from the assignments read
    await within(canvasElement).findByText("Lena Fischer");
  },
};

const full = view({
  stakeholders: [
    champion,
    {
      contact_id: "c2",
      contact_name: "Bảo Nguyễn",
      role: "economic_buyer",
      engaged: true,
      last_inbound_at: "2026-10-09T12:00:00Z",
      last_inbound_precision: "day",
    },
    {
      contact_id: "c3",
      contact_name: "Linh Phạm",
      role: "influencer",
      engaged: false,
    },
  ],
});

export const FullCommitteePhone: Story = {
  ...PHONE,
  render: () => <Card coverage={full} />,
  play: async ({ canvasElement }) => {
    // state: our team arrives from the assignments read
    await within(canvasElement).findByText("Lena Fischer");
  },
};

export const FullCommitteeWide: Story = {
  ...WIDE,
  render: () => <Card coverage={full} width={WIDE_COLUMN} />,
  play: async ({ canvasElement }) => {
    // state: our team arrives from the assignments read
    await within(canvasElement).findByText("Lena Fischer");
  },
};

// The seats Margince took from the deal's own records: a colleague a chat
// summary named, and the contact its description names.
const addedTeam = [
  held(OWNER, "Lena Fischer", "Sales owner"),
  { ...held("u5", "Josh Ziethen", "On the deal"), source: "deal_seats" },
];
const addedEdges = [
  {
    id: "rel-c1",
    kind: "deal_stakeholder",
    deal_id: DEAL,
    contact_id: "c1",
    role: "champion",
    is_current_primary: false,
    source: "deal_seats",
    can_archive: true,
    can_update: true,
    version: 1,
    created_at: "2026-12-09T09:00:00Z",
    updated_at: "2026-12-09T09:00:00Z",
  },
];

/** Seats Margince added carry the indigo mark; their verbs show on hover. */
export const AddedByMarginceWide: Story = {
  ...WIDE,
  render: () => (
    <Card
      coverage={oneStakeholder}
      width={WIDE_COLUMN}
      team={addedTeam}
      edges={addedEdges}
    />
  ),
  play: async ({ canvasElement }) => {
    // state: the marks arrive with the assignments and relationships reads
    await within(canvasElement).findByText("Josh Ziethen");
  },
};

export const AddedByMargincePhone: Story = {
  ...PHONE,
  render: () => (
    <Card coverage={oneStakeholder} team={addedTeam} edges={addedEdges} />
  ),
  play: async ({ canvasElement }) => {
    // state: the marks arrive with the assignments and relationships reads
    await within(canvasElement).findByText("Josh Ziethen");
  },
};
