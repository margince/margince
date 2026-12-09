// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import type { components } from "../../../api/schema";
import { OverflowMenu } from "../../../design-system/overflowmenu";
import { en } from "../../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { MovePipelineAction } from "./movepipeline";

// Move to pipeline as a row of an open deal's menu: a picker face that leads
// with its glyph like the rows around it.
const meta: Meta = { title: "Records/Deal 360/Move to pipeline" };
export default meta;
type Story = StoryObj;

type Deal = components["schemas"]["Deal"];

const DEAL: Deal = {
  id: "d-1",
  name: "ERP connector, phase 2",
  pipeline_id: "sales",
  stage_id: "discovery",
  status: "open",
  source: "manual",
  captured_by: "human:u-1",
  writable: true,
  version: 4,
  created_at: "2026-09-01T09:00:00Z",
  updated_at: "2026-09-01T09:00:00Z",
};

const PIPELINES = [
  { id: "sales", name: "Sales" },
  { id: "renewals", name: "Renewals" },
];

export const InTheRecordMenu: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /pipelines": () =>
        jsonResponse({ data: PIPELINES, page: { next_cursor: null } }),
    });
    return (
      <StoryProviders>
        <OverflowMenu label={en["record.moreActions"]} glyphs="action">
          <MovePipelineAction deal={DEAL} />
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
      name: en["deal.movePipeline"],
    });
    await expect(
      row.querySelector(":scope > .action-glyph")?.getAttribute("data-action"),
    ).toBe("movePipeline");
  },
};
