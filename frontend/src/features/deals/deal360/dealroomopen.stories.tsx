// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { OpenRoomCard } from "./dealroomopen";

// The card a deal with no room shows a rep who may open one. It says what a
// room is for, and its verb opens the form that names the room.

const meta: Meta = {
  title: "Records/Deal 360/Open a room",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function card() {
  installFetchStub({
    "GET /me": meRoute({ deal_room: ["read", "create", "update"] }),
  });
  return (
    <StoryProviders>
      <OpenRoomCard dealId="deal-1" dealName="Fleet telematics" />
    </StoryProviders>
  );
}

export const Card: Story = { render: card };

export const CardDark: Story = {
  globals: { theme: "dark" },
  render: card,
};

/** The verb opens the form that names the room, or copies one. */
export const OpeningARoom: Story = {
  render: card,
  play: async ({ canvasElement }) => {
    // state: the form opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["room.create.open"],
      }),
    );
    await screen.findByRole("dialog");
  },
};
