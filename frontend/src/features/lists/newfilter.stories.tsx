// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { listsMe, TEAM_ID } from "../../testing/lists.fixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { NewFilterAction, RecordTypeChoices } from "./newfilter";

const meta: Meta = {
  title: "Patterns/Filters and views/New filter choices",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function stubbed(node: ReactNode) {
  installFetchStub({ "GET /me": listsMe(true, [TEAM_ID]) });
  return <StoryProviders>{node}</StoryProviders>;
}

// The record types as a first-run note lays them out.
export const ChoicesInARow: Story = {
  render: () => stubbed(<RecordTypeChoices layout="row" />),
};

export const ChoicesInARowDark: Story = {
  ...ChoicesInARow,
  globals: { theme: "dark" },
};

// A record type pressed: the verb starts that type's filter at once.
export const ForOneType: Story = {
  render: () => stubbed(<NewFilterAction type="companies" />),
};

// No type pressed: the verb asks which records first.
export const AskingWhichRecords: Story = {
  render: () => stubbed(<NewFilterAction type="all" />),
  play: async ({ canvasElement }) => {
    // state: the choices open only on a press of New filter.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["filters.library.newFilter"],
      }),
    );
    await within(document.body).findByText(
      englishCopy["filters.library.whichRecords"],
    );
  },
};
