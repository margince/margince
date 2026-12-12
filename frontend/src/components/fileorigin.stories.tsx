// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../api/schema";
import { StoryProviders } from "../testing/story-utils";
import { FileOrigin } from "./fileorigin";

// The line under a Documents row that says where its file came from.
// fileorigin.test.tsx checks each wording; these show them.

type AttachmentOrigin = components["schemas"]["AttachmentOrigin"];

const meta = {
  title: "Components/Text and data display/File origin",
  component: FileOrigin,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof FileOrigin>;

export default meta;
type Story = StoryObj<typeof meta>;

function origin(overrides: Partial<AttachmentOrigin>): AttachmentOrigin {
  return {
    activity_id: "a-1",
    kind: "message",
    occurred_at: "2026-12-11T01:45:00Z",
    occurred_precision: "instant",
    ...overrides,
  };
}

export const FromTheSender: Story = {
  args: {
    origin: origin({
      direction: "inbound",
      sender: { display_name: "Lan Pham", address: "" },
    }),
  },
};

// A file the team sent from a company chat account, which names no member.
export const FromYourTeam: Story = {
  args: { origin: origin({ direction: "outbound" }) },
  play: async ({ canvasElement }) => {
    await expect(
      within(canvasElement).getByText("From your team"),
    ).toBeInTheDocument();
  },
};

export const FromAnUnknownSender: Story = {
  args: { origin: origin({ direction: "inbound" }) },
};

// A mail opens in the page's drawer from its line.
export const AMailThatOpens: Story = {
  args: {
    origin: origin({
      kind: "email",
      subject: "Signed order",
      sender: { display_name: "Lan Pham", address: "lan@example.com" },
    }),
    onOpenEmail: () => undefined,
  },
};
