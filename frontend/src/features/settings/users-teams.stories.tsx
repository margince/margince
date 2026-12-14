// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MemberTeamsField } from "./users-teams";

// The teams a member is on, as the invite and edit dialogs both offer them. A
// sub-team names its parent, and a deactivated member may only leave. A rep
// sees the field without changing it. A workspace with no team starts its first.

type Team = components["schemas"]["Team"];

const meta: Meta = {
  title: "Settings/People/Members/Member teams",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const TEAMS: Team[] = [
  { id: "t-dach", name: "DACH Sales", member_count: 6 },
  {
    id: "t-munich",
    name: "Munich",
    parent_team_id: "t-dach",
    member_count: 2,
  },
  { id: "t-nordics", name: "Nordics", member_count: 4 },
  { id: "t-key", name: "Key Accounts", member_count: 1 },
];

function Field({
  start,
  canManage,
  joinable,
}: Readonly<{
  start: readonly string[];
  canManage: boolean;
  joinable?: (teamId: string) => boolean;
}>) {
  const [value, setValue] = useState<string[]>([...start]);
  return (
    <MemberTeamsField
      value={value}
      onChange={setValue}
      canManage={canManage}
      joinable={joinable}
    />
  );
}

function field(
  teams: readonly Team[],
  start: readonly string[],
  canManage = true,
  joinable?: (teamId: string) => boolean,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /teams": () =>
        jsonResponse({ data: teams, page: { has_more: false } }),
    });
    return (
      <StoryProviders>
        <Field start={start} canManage={canManage} joinable={joinable} />
      </StoryProviders>
    );
  };
}

export const OnTwoTeams: Story = {
  render: field(TEAMS, ["t-dach", "t-munich"]),
};

export const DeactivatedMayOnlyLeave: Story = {
  render: field(TEAMS, ["t-nordics"], true, (id) => id === "t-nordics"),
};

export const ReadOnlyForARep: Story = {
  render: field(TEAMS, ["t-key"], false),
};

export const NoTeamsYet: Story = { render: field([], []) };
