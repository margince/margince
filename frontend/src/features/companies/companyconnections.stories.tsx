// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { emptyRollup } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ConnectionsChapter } from "./companyconnections";

const meta: Meta = {
  title: "Records/Company 360/Connections",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Company = components["schemas"]["Company"];
type Relationship = components["schemas"]["Relationship"];

const company: Company = {
  id: "o-1",
  writable: true,
  display_name: "Brandt Automotive GmbH",
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const PARTNERS: Relationship[] = [
  {
    id: "rel-1",
    kind: "partner_of",
    company_id: "o-1",
    counterparty_company_id: "o-2",
    role: "Reseller",
    is_current_primary: true,
    started_at: "2024-03-01",
    source: "manual",
    captured_by: "human:u1",
    version: 1,
    can_update: true,
    can_archive: true,
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-06-01T08:00:00Z",
  },
];

function ChapterStory({
  parent,
  linked = [],
  companies = 1,
  canEdit = true,
}: Readonly<{
  parent?: string;
  linked?: readonly Relationship[];
  companies?: number;
  canEdit?: boolean;
}>) {
  installFetchStub({
    "GET /me": meRoute({
      company: ["read", "update"],
      contact: ["read", "update"],
      relationship: ["read", "create", "update", "delete"],
    }),
    "GET /relationships": () =>
      jsonResponse({
        data: linked,
        page: { next_cursor: null, has_more: false },
      }),
    "GET /companies/o-1/hierarchy-rollup": () =>
      jsonResponse({ ...emptyRollup, aggregated_account_count: companies }),
    "GET /records/references": () =>
      jsonResponse({
        data: [
          { id: "o-2", name: "Lindgren Fleet Partners", archived: false },
          { id: "o-7", name: "Brandt Holding SE", archived: false },
        ],
      }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 760, containerType: "inline-size" }}>
        <ConnectionsChapter
          company={{ ...company, parent_company_id: parent, writable: canEdit }}
          canEdit={canEdit}
        />
      </div>
    </StoryProviders>
  );
}

export const Empty: Story = { render: () => <ChapterStory /> };

export const ReadOnly: Story = {
  render: () => <ChapterStory canEdit={false} />,
};

export const Linked: Story = {
  render: () => <ChapterStory parent="o-7" linked={PARTNERS} companies={3} />,
};

export const LinkedPhone: Story = { ...Linked, tags: ["uat-phone"] };

export const LinkedDark: Story = { ...Linked, globals: { theme: "dark" } };
