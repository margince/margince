// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { FormOwnerCell, OwnerField } from "./webformowner";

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
      <FormOwnerCell ownerId="u-anna" handled={false} />
    </Frame>
  ),
};

export const Unowned: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell ownerId={null} handled={false} />
    </Frame>
  ),
};

export const TeamClaimsRow: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell ownerId={null} claimTeamId="t-sales" handled={false} />
    </Frame>
  ),
};

export const InquiryHandling: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell ownerId="u-anna" handled />
    </Frame>
  ),
};

export const OwnerLeft: Story = {
  render: () => (
    <Frame>
      <FormOwnerCell ownerId="u-lena" handled={false} />
    </Frame>
  ),
};

export const OwnerPicker: Story = {
  render: () => (
    <Frame>
      <OwnerField ownerId="u-anna" claimTeamId="" onChange={() => undefined} />
    </Frame>
  ),
};

export const TeamClaims: Story = {
  render: () => (
    <Frame>
      <OwnerField ownerId="" claimTeamId="t-sales" onChange={() => undefined} />
    </Frame>
  ),
};
