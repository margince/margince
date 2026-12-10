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
import { InquiryTakeButton } from "./worklist.inquiryassignment";
import type { WorklistItem } from "./worklist.queries";

const inquiry: WorklistItem = {
  occurred_precision: "instant",
  id: "01a05500-0000-7000-8000-0000000000i1",
  source: "task",
  category: "tasks",
  level: 3,
  consequence: "task_slips",
  title: "Send the renewal terms",
  because: [],
  actions: ["complete", "snooze", "take"],
  version: 2,
  kind: "website_inquiry",
};

const meta = {
  title: "Records/Worklist/Inquiry take",
  component: InquiryTakeButton,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({}, { roles: ["rep"] }) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
} satisfies Meta<typeof InquiryTakeButton>;
export default meta;

type Story = StoryObj<typeof meta>;

/** On the row's line: the words alone, as every verb beside it. */
export const OnTheLine: Story = {
  args: { item: inquiry },
};

/** Folded into a card's menu: the same verb, led by the take glyph. */
export const InTheMenu: Story = {
  args: { item: inquiry },
  render: (args) => (
    <OverflowMenu label={en["record.moreActions"]} glyphs="action">
      <InquiryTakeButton {...args} />
    </OverflowMenu>
  ),
  play: async ({ canvasElement }) => {
    // state: the line mounts on the first press of the menu's trigger
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: en["record.moreActions"],
      }),
    );
    await waitFor(() =>
      expect(
        document.querySelector('.overflow-menu-items [data-action="take"]'),
      ).not.toBeNull(),
    );
  },
};
