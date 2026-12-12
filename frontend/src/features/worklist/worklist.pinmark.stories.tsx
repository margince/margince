// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { PinnedMark } from "./worklist.pinmark";

const meta = {
  title: "Records/Worklist/Pin mark",
  component: PinnedMark,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof PinnedMark>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The mark beside a pinned row's name, named for a screen reader. */
export const Mark: Story = {};

/** Pointed at, the mark says in words what the pin means. */
export const Told: Story = {
  play: async ({ canvasElement }) => {
    // state: the tip opens on hover
    await userEvent.hover(
      within(canvasElement).getByRole("img", {
        name: en["worklist.pinnedMark"],
      }),
    );
    await waitFor(() =>
      expect(
        within(canvasElement.ownerDocument.body).getByRole("tooltip"),
      ).toBeTruthy(),
    );
  },
};

export const MarkDark: Story = {
  globals: { theme: "dark" },
};
