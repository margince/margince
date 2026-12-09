// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import { OverflowMenu } from "../../design-system/overflowmenu";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ImportActivitiesAction } from "./contactimportaction";

// Import activities as a row of the contact's menu, which draws it only for a
// reader holding both import grants.
const meta: Meta = { title: "Records/Contact 360/Import activities" };
export default meta;
type Story = StoryObj;

export const InTheRecordMenu: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ import_run: ["create", "update"] }),
    });
    return (
      <StoryProviders>
        <OverflowMenu label={en["record.moreActions"]} glyphs="action">
          <ImportActivitiesAction contactId="p-1" />
        </OverflowMenu>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["record.moreActions"],
      }),
    );
    const row = await screen.findByRole("button", {
      name: en["contact.action.importActivities"],
    });
    await expect(
      row.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
    ).toBe("importActivities");
  },
};
