// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { OverflowMenu } from "../../design-system/overflowmenu";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealRelevanceAction } from "./dealdecline";

// Not about this deal, as a row of a deal timeline entry's menu.
const meta: Meta = { title: "Records/Deal 360/Not about this deal" };
export default meta;
type Story = StoryObj;

type Activity = components["schemas"]["Activity"];

const ENTRY: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "11111111-1111-4111-8111-111111111111",
  kind: "note",
  occurred_at: "2026-09-01T09:12:00Z",
  source: "manual",
  is_done: false,
  captured_by: "human:u1",
  created_at: "2026-09-01T09:12:00Z",
  updated_at: "2026-09-01T09:12:00Z",
  subject: "Fleet sizing call",
  content_state: "available",
  writable: true,
  version: 3,
};

export const InTheEntryMenu: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["read", "update"] }) });
    return (
      <StoryProviders>
        <OverflowMenu label={en["record.moreActions"]} glyphs="action">
          <DealRelevanceAction activity={ENTRY} dealId="d-1" />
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
      name: en["dealDecline.action"],
    });
    await expect(
      row.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
    ).toBe("notAboutDeal");
  },
};
