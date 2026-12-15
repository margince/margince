// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealStageChip } from "./dealstagechip";
import type { DealStandingInputs } from "./dealstanding";
import { DEAL, drifting, stageHistory } from "./dealstanding.fixtures";

// The deal's stage in its head, opening the pipeline with the days on each
// stage, the moves to the others, and Won and Lost.

const meta: Meta = {
  title: "Records/Deal 360/Stage chip",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function chip(inputs: DealStandingInputs) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /field-history": stageHistory,
    });
    return (
      <StoryProviders>
        <DealStageChip inputs={inputs} />
      </StoryProviders>
    );
  };
}

/** An open deal: the panel holds every stage, Won and Lost. */
export const Open: Story = {
  render: chip(drifting),
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the chip opens the ladder in its panel
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: /Stage:/ }),
    );
    await expect(
      within(canvasElement.ownerDocument.body).getByRole("dialog"),
    ).toBeVisible();
  },
};

/** A won deal: the ladder stands on a green rung and offers no move. */
export const Won: Story = {
  render: chip({
    ...drifting,
    deal: { ...DEAL, status: "won", closed_at: "2026-08-12T12:00:00Z" },
    ladder: { ...drifting.ladder, advanceRefused: true },
  }),
};
