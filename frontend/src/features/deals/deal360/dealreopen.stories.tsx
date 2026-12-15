// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import type { components } from "../../../api/schema";
import { OverflowMenu } from "../../../design-system/overflowmenu";
import { en } from "../../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { ReopenAction } from "./dealreopen";

// Reopen as a row of a closed deal's menu, beside Change close date.
const meta: Meta = { title: "Records/Deal 360/Reopen" };
export default meta;
type Story = StoryObj;

type Stage = components["schemas"]["Stage"];

const OPEN_STAGES: Stage[] = [
  {
    id: "proposal",
    pipeline_id: "sales",
    name: "Proposal",
    position: 1,
    semantic: "open",
    win_probability: 40,
  },
];

export const InTheRecordMenu: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ deal: ["read", "update"] }) });
    return (
      <StoryProviders>
        <OverflowMenu label={en["record.moreActions"]} glyphs="action">
          <ReopenAction dealId="d-1" dealVersion={4} openStages={OPEN_STAGES} />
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
    const row = await screen.findByRole("button", { name: en["deal.reopen"] });
    await expect(
      row.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
    ).toBe("reopen");
  },
};
