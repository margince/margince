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
import { DemoteAction } from "./leads.promotion";

// Reverse qualification as a row of a promoted lead's menu: the one way back
// out of a promotion.
const meta: Meta = { title: "Records/Leads/Reverse qualification" };
export default meta;
type Story = StoryObj;

export const InTheRecordMenu: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ lead: ["read", "update"] }) });
    return (
      <StoryProviders>
        <OverflowMenu label={en["record.moreActions"]} glyphs="action">
          <DemoteAction id="l-1" />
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
    const row = await screen.findByRole("button", { name: en["lead.demote"] });
    await expect(
      row.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
    ).toBe("reverseQualification");
  },
};
