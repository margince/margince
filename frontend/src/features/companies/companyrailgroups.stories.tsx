// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyRail } from "./companyrail";

// The details' People and More details: who holds the account, and its
// reference data folded under More details.

const meta: Meta = {
  title: "Records/Company 360/People and more",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Company = components["schemas"]["Company"];

// The signed-in member of meFixture.
const YOU = "00000000-0000-4000-8000-000000000001";

const company: Company = {
  writable: true,
  id: "o-1",
  workspace_id: "w-1",
  display_name: "Brandt Automotive GmbH",
  status: "customer",
  owner_id: "u-2",
  address: { line1: "Leopoldstr. 1", city: "München", country: "DE" },
  captured_by: "human:u-2",
  source: "manual",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

function People({ record }: Readonly<{ record: Company }>) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read", "update"] }),
    "GET /users": () =>
      jsonResponse({
        data: [{ id: "u-2", display_name: "Dana Fischer" }],
        page: { has_more: false, next_cursor: null },
      }),
    "GET /users/names": () =>
      jsonResponse({ data: [{ id: "u-2", display_name: "Dana Fischer" }] }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 340 }}>
        <CompanyRail company={record} loading={false} />
      </div>
    </StoryProviders>
  );
}

export const Yours: Story = {
  render: () => <People record={{ ...company, owner_id: YOU }} />,
};

export const Colleagues: Story = {
  render: () => <People record={{ ...company, writable: false }} />,
};

// An unowned account keeps its owner row only for a reader who may claim it.
export const Unowned: Story = {
  render: () => <People record={{ ...company, owner_id: undefined }} />,
};
