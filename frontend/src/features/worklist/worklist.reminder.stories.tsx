// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { OverflowMenu } from "../../design-system/atoms";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { WorklistItem } from "./worklist.queries";
import { RowTaskReminder } from "./worklist.reminder";

const mine: WorklistItem = {
  occurred_precision: "instant",
  id: "01a05500-0000-7000-8000-0000000000r1",
  source: "task",
  category: "tasks",
  level: 3,
  consequence: "task_slips",
  title: "Send the renewal terms",
  because: [],
  actions: ["complete", "snooze", "take"],
  version: 2,
  owner: { kind: "user", id: meFixture().user.id, label: "Demo Rep" },
};

const meta = {
  title: "Records/Worklist/Task reminder line",
  component: RowTaskReminder,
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
} satisfies Meta<typeof RowTaskReminder>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The reader's own task: "Remind me", led by the bell in the row's menu. */
export const OnTheReadersOwnTask: Story = {
  args: { item: mine },
  play: async ({ canvasElement }) => {
    // state: the line mounts on the first press of the menu's trigger
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["record.moreActions"],
      }),
    );
    await waitFor(() =>
      expect(
        document.querySelector('.overflow-menu-items [data-action="remind"]'),
      ).not.toBeNull(),
    );
  },
};
