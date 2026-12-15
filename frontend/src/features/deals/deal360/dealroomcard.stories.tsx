// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealRoomCard } from "./dealroomcard";

// The deal's room on its Overview. A deal with no room yet is one line, with
// Set up as the head's verb.

const meta: Meta<typeof DealRoomCard> = {
  title: "Records/Deal 360/Room card",
  component: DealRoomCard,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: 420 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof DealRoomCard>;

export const NoRoom: Story = {
  args: { dealId: "d1", onOpen: () => undefined },
  render: (args) => {
    installFetchStub({ "GET /deal-rooms": () => jsonResponse(emptyPage) });
    return <DealRoomCard {...args} />;
  },
};
