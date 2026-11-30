// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import {
  listsMe,
  liveList,
  TEAM_ID,
  teamsPage,
} from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ListSettingsAction } from "./listsettings";
import { ListAudienceFields } from "./listsharing";

// Who can find a list, and for a team audience which team: one of the reader's
// or all of them. Saving a filter as a list asks it in "Save this filter".
const meta: Meta = { title: "Patterns/List sharing" };
export default meta;

type Story = StoryObj;

function routes() {
  installFetchStub({
    "GET /me": listsMe(true, [TEAM_ID]),
    "GET /teams": () => jsonResponse(teamsPage),
  });
}

export const TeamAudience: Story = {
  render: () => {
    routes();
    return (
      <StoryProviders>
        <ListAudienceFields
          value={{ sharing: "team", teamId: TEAM_ID }}
          onChange={() => undefined}
          ownerIsReader
        />
      </StoryProviders>
    );
  },
};

/** A reader in no team: "A team" is barred, and the hint says why. */
export const ReaderInNoTeam: Story = {
  render: () => {
    installFetchStub({
      "GET /me": listsMe(true),
      "GET /teams": () => jsonResponse({ data: [], page: { has_more: false } }),
    });
    return (
      <StoryProviders>
        <ListAudienceFields
          value={{ sharing: "private", teamId: null }}
          onChange={() => undefined}
          ownerIsReader
        />
      </StoryProviders>
    );
  },
};

export const EditList: Story = {
  render: () => {
    routes();
    return (
      <StoryProviders>
        <ListSettingsAction list={{ ...liveList, team_id: TEAM_ID }} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the editor opens only on a press of Edit list.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Edit list" }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};
