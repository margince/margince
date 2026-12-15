// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { StandInCaption, StandInDecision } from "./held-threads.standin";

type HeldThread = components["schemas"]["HeldThread"];

// A departed colleague's held business thread, handed to the reader. The row
// names whose mail it is and offers the two decisions for that colleague.
const handedOver: HeldThread = {
  thread_key: "t-standin",
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
  kind: "business",
  subject: "Angebot Q4 — Rückfragen",
  on_behalf_of: {
    user_id: "01a05500-0000-7000-8000-0000000000d1",
    display_name: "Mira Weber",
  },
};

const meta = {
  title: "Settings/You/Connections/Held threads/Stand-in",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

export const HandedOver: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({}) });
    return (
      <StoryProviders>
        <StandInCaption row={handedOver} />
        <StandInDecision row={handedOver} />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: both decisions name the colleague's mail, not the reader's own
    await expect(await screen.findByText(/Mira Weber/)).toBeVisible();
    await expect(
      await screen.findByRole("button", {
        name: en["heldThreads.standInShare"],
      }),
    ).toBeVisible();
    await expect(
      await screen.findByRole("button", {
        name: en["heldThreads.standInKeep"],
      }),
    ).toBeVisible();
  },
};

// Mail that is the reader's own has no stand-in: nothing is drawn.
export const OwnMail: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({}) });
    const { on_behalf_of: _handed, ...own } = handedOver;
    return (
      <StoryProviders>
        <StandInCaption row={own} />
        <StandInDecision row={own} />
        <span>No stand-in</span>
      </StoryProviders>
    );
  },
};
