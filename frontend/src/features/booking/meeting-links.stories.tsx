// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { bookingProfile } from "../../testing/book.testkit";
import { bookingFrame } from "./book.storykit";
import { BookingLinksCard } from "./meeting-links";

// The booking link's own menu. The card in its other states is in
// meeting-cards.stories.tsx.
const meta: Meta = {
  title: "Settings/You/Meetings/Booking link menu",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const LinkMenu: Story = {
  render: bookingFrame(() => <BookingLinksCard profile={bookingProfile} />),
  play: async ({ canvasElement }) => {
    // state: the link's menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: /^More actions for /,
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: en["scheduling.replaceAddress"],
    });
  },
};

export const LinkMenuPhone: Story = {
  ...LinkMenu,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
