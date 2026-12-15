// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { listsMe, TEAM_ID, teamsPage } from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { NewShortlistAction } from "./newshortlist";

const meta: Meta = { title: "Patterns/Filters and views/New Shortlist" };
export default meta;

type Story = StoryObj;

/** New Shortlist pressed: its name, what it is for, its record type and audience. */
export const StartingAShortlist: Story = {
  render: () => {
    installFetchStub({
      "GET /me": listsMe(true, [TEAM_ID]),
      "GET /teams": () => jsonResponse(teamsPage),
    });
    return (
      <StoryProviders>
        <NewShortlistAction />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the dialog opens only on a press of New Shortlist.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["lists.newShortlist"],
      }),
    );
    await within(document.body).findByRole("dialog");
  },
};
