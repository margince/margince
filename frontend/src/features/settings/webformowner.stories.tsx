// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { DestinationFields, FormOwnerCell } from "./webformowner";

// Who a web form's new leads go to: the owner column of the forms table, and
// the owner picker of the form drawer.
function routeSeats() {
  installFetchStub({
    "GET /users": () =>
      jsonResponse({
        data: [
          {
            id: "u-anna",
            email: "anna@margince.test",
            display_name: "Anna Weber",
            status: "active",
            is_agent: false,
          },
          {
            id: "u-tom",
            email: "tom@margince.test",
            display_name: "Tom Becker",
            status: "active",
            is_agent: false,
          },
          {
            id: "u-rita",
            email: "rita@margince.test",
            display_name: "Rita Santos",
            status: "active",
            is_agent: false,
          },
        ],
        page: { next_cursor: null, has_more: false },
      }),
    "GET /teams": () =>
      jsonResponse({
        data: [{ id: "t-sales", name: "Sales" }],
        page: { next_cursor: null, has_more: false },
      }),
    "GET /users/names": () =>
      jsonResponse({
        data: [
          { id: "u-anna", display_name: "Anna Weber", departed: false },
          { id: "u-tom", display_name: "Tom Becker", departed: false },
          { id: "u-rita", display_name: "Rita Santos", departed: false },
          { id: "u-lena", display_name: "Lena Hoffmann", departed: true },
        ],
      }),
  });
}

function Frame({ children }: Readonly<{ children: React.ReactNode }>) {
  routeSeats();
  return (
    <StoryProviders>
      <div style={{ maxWidth: 480 }}>{children}</div>
    </StoryProviders>
  );
}

const meta: Meta = {
  title: "Settings/Data/Website forms/Form owner",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const NamedOwner: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell form={{ owner_id: "u-anna" }} />
    </Frame>
  ),
};

export const Unowned: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell form={{ owner_id: null }} />
    </Frame>
  ),
};

export const TeamClaimsRow: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell form={{ claim_team_id: "t-sales" }} />
    </Frame>
  ),
};

export const InquiryHandling: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell
        form={{ owner_id: "u-anna", handling_automation_id: "a-plan" }}
      />
    </Frame>
  ),
};

export const OwnerLeft: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell
        form={{ owner_id: "u-lena", idle_owner_ids: ["u-lena"] }}
      />
    </Frame>
  ),
};

export const OwnerPicker: Story = {
  render: () => (
    <Frame>
      <DestinationFields
        draft={{ colleagues: ["u-anna"], claimTeamId: "", notifyOwner: true }}
        errors={new Map()}
        onChange={() => undefined}
      />
    </Frame>
  ),
};

export const TeamClaims: Story = {
  render: () => (
    <Frame>
      <DestinationFields
        draft={{ colleagues: [], claimTeamId: "t-sales", notifyOwner: true }}
        errors={new Map()}
        onChange={() => undefined}
      />
    </Frame>
  ),
};

export const TwoShareRow: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell form={{ claimant_ids: ["u-anna", "u-tom"] }} />
    </Frame>
  ),
};

export const SeveralShareRow: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell
        form={{
          claimant_ids: ["u-anna", "u-tom", "u-rita", "u-lena"],
          idle_owner_ids: ["u-lena"],
        }}
      />
    </Frame>
  ),
};
