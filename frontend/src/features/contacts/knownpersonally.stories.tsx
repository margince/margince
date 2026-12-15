// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { KnownPersonallyAction } from "./knownpersonally";

const meta = {
  title: "Records/Contact 360/Known personally",
  component: KnownPersonallyAction,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof KnownPersonallyAction>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Unmarked: Story = {
  args: { contactId: "p-1", event: undefined, mayWrite: true },
};

export const Marked: Story = {
  args: {
    contactId: "p-1",
    event: {
      kind: "known_personally",
      occurred_at: "2026-12-10T09:00:00Z",
      note: "We met at the trade fair.",
    },
    mayWrite: true,
  },
};

export const ReadOnly: Story = {
  args: { contactId: "p-1", event: undefined, mayWrite: false },
};
