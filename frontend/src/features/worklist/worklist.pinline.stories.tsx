// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { OverflowMenu } from "../../design-system/atoms";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { PinLine } from "./worklist.pinline";
import type { WorklistItem } from "./worklist.queries";

const row: WorklistItem = {
  occurred_precision: "instant",
  id: "01a05500-0000-7000-8000-0000000000p1",
  source: "task",
  category: "tasks",
  level: 3,
  consequence: "task_slips",
  title: "Send the renewal terms",
  because: [],
  actions: ["complete", "snooze", "take"],
  version: 2,
};

const meta = {
  title: "Records/Worklist/Pin line",
  component: PinLine,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({}, { roles: ["rep"] }) });
      return (
        <StoryProviders>
          <OverflowMenu label={en["record.moreActions"]} glyphs="action">
            <Story />
          </OverflowMenu>
        </StoryProviders>
      );
    },
  ],
} satisfies Meta<typeof PinLine>;
export default meta;

type Story = StoryObj<typeof meta>;

/** A row the ranking placed: Pin, led by its glyph in the row's menu. */
export const Unpinned: Story = {
  args: { item: row },
  play: async ({ canvasElement }) => {
    // state: the line mounts on the first press of the menu's trigger
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["record.moreActions"],
      }),
    );
    await waitFor(() =>
      expect(
        document.querySelector('.overflow-menu-items [data-action="pin"]'),
      ).not.toBeNull(),
    );
  },
};

/** A row the reader pinned: Unpin, with the pin struck through. */
export const Pinned: Story = {
  args: { item: { ...row, because: [{ kind: "pinned" }] } },
  play: async ({ canvasElement }) => {
    // state: the line mounts on the first press of the menu's trigger
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["record.moreActions"],
      }),
    );
    await waitFor(() =>
      expect(
        document.querySelector('.overflow-menu-items [data-action="unpin"]'),
      ).not.toBeNull(),
    );
  },
};
