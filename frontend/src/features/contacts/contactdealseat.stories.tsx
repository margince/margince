// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent } from "storybook/test";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { SeatEdit } from "./contactdealseat";

// One seat's Edit on a contact's Deals tab: an ended seat a reader may change,
// and its editor open. Then the two that draw none: a colleague's deal, and a
// role that may not change seats.

const meta: Meta = {
  title: "Records/Contact 360/Seat edit",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const ENDED_SEAT = {
  relationship_id: "r-2",
  deal_id: "d-2",
  deal_title: "Phase two services",
  role: "user",
  seat_current: false,
};

function Seat({
  mayEdit,
  mayChangeDeal = true,
}: Readonly<{ mayEdit: boolean; mayChangeDeal?: boolean }>) {
  stubWithSession(
    {
      "GET /relationships": () =>
        jsonResponse({
          data: [
            {
              id: "r-2",
              kind: "deal_stakeholder",
              contact_id: "p-1",
              deal_id: "d-2",
              role: "user",
              ended_at: "2026-07-31",
              is_current_primary: false,
              can_update: mayChangeDeal,
              source: "manual",
              captured_by: "human:u-1",
              version: 1,
              created_at: "2026-06-01T08:00:00Z",
              updated_at: "2026-06-01T08:00:00Z",
            },
          ],
          page: { has_more: false },
        }),
    },
    { relationship: mayEdit ? ["read", "update"] : ["read"] },
  );
  return (
    <StoryProviders>
      <SeatEdit contactId="p-1" role={ENDED_SEAT} />
    </StoryProviders>
  );
}

export const EndedSeat: Story = { render: () => <Seat mayEdit /> };

export const EditorOpen: Story = {
  render: () => <Seat mayEdit />,
  play: async () => {
    // state: the editor opens only on a press, which no prop reaches.
    await userEvent.click(
      await screen.findByRole("button", {
        name: "Edit role on Phase two services",
      }),
    );
    await expect(await screen.findByRole("dialog")).toBeTruthy();
  },
};

// A colleague's deal: the role may change seats, and not this one.
export const NotYourDeal: Story = {
  render: () => <Seat mayEdit mayChangeDeal={false} />,
};

export const NoGrant: Story = {
  render: () => <Seat mayEdit={false} />,
};
