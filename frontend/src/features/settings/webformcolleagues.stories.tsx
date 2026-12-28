// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ColleaguesField } from "./webformcolleagues";

const COLLEAGUES = [
  ["u-anna", "Anna Weber"],
  ["u-tom", "Tom Becker"],
  ["u-rita", "Rita Santos"],
  ["u-mia", "Mia Keller"],
].map(([id = "", display_name = ""]) => ({
  id,
  display_name,
  email: `${id.slice(2)}@margince.test`,
  status: "active",
  is_agent: false,
  departed: false,
}));
const PAGE = { next_cursor: null, has_more: false };

function Live({
  colleagues = [],
  claimTeamId = "",
  idle = [],
  error,
}: Readonly<{
  colleagues?: readonly string[];
  claimTeamId?: string;
  idle?: readonly string[];
  error?: string;
}>) {
  installFetchStub({
    "GET /users": () => jsonResponse({ data: COLLEAGUES, page: PAGE }),
    "GET /teams": () =>
      jsonResponse({
        data: [{ id: "t-desk", name: "Front desk" }],
        page: PAGE,
      }),
    "GET /users/names": () =>
      jsonResponse({
        data: [
          ...COLLEAGUES,
          { id: "u-lena", display_name: "Lena Hoffmann", departed: true },
        ],
      }),
  });
  const [chosen, setChosen] = useState(colleagues);
  const [team, setTeam] = useState(claimTeamId);
  return (
    <StoryProviders>
      <div style={{ maxWidth: 480 }}>
        <ColleaguesField
          colleagues={chosen}
          claimTeamId={team}
          idle={idle}
          error={error}
          onChange={(next) => {
            setTeam("");
            setChosen(next);
          }}
        />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof ColleaguesField> = {
  title: "Settings/Data/Website forms/Form colleagues",
  component: ColleaguesField,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const Nobody: Story = { render: () => <Live /> };

export const OneOwner: Story = {
  render: () => <Live colleagues={["u-anna"]} />,
};

export const Several: Story = {
  render: () => <Live colleagues={["u-anna", "u-tom"]} />,
};

export const OneOfThemLeft: Story = {
  render: () => <Live colleagues={["u-anna", "u-lena"]} idle={["u-lena"]} />,
};

export const OneMayNotEditLeads: Story = {
  render: () => <Live colleagues={["u-anna", "u-rita"]} idle={["u-rita"]} />,
};

export const RefusedOnSave: Story = {
  render: () => (
    <Live
      colleagues={["u-anna", "u-rita"]}
      error="Rita Santos may not edit leads. Choose somebody else, or change their role under Members."
    />
  ),
};

export const SavedTeam: Story = {
  render: () => <Live claimTeamId="t-desk" />,
};
