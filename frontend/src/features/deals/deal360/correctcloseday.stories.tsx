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
import { CorrectCloseDayAction } from "./correctcloseday";

// Change close date as a row of a closed deal's menu: the day it closed,
// corrected by a person.
const meta: Meta = { title: "Records/Deal 360/Change close date" };
export default meta;
type Story = StoryObj;

type Deal = components["schemas"]["Deal"];

const DEAL: Deal = {
  id: "d-1",
  name: "ERP connector, phase 2",
  pipeline_id: "sales",
  stage_id: "won",
  status: "won",
  closed_at: "2026-09-12T10:00:00Z",
  source: "manual",
  captured_by: "human:u-1",
  writable: true,
  version: 4,
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-12T10:00:00Z",
};

export const InTheRecordMenu: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ deal: ["read", "update"] }) });
    return (
      <StoryProviders>
        <OverflowMenu label={en["record.moreActions"]} glyphs="action">
          <CorrectCloseDayAction deal={DEAL} />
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
      name: en["deal.card.changeCloseDate"],
    });
    await expect(
      row.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
    ).toBe("changeCloseDate");
  },
};
