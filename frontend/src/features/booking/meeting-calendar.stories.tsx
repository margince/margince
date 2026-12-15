// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { en } from "../../i18n/en";
import { bookingConnection, bookingProfile } from "../../testing/book.testkit";
import { jsonResponse } from "../../testing/story-utils";
import { bookingFrame } from "./book.storykit";
import { MeetingCalendarCard } from "./meeting-calendar";

// A calendar that must be signed in again: Reconnect is its verb, and the way
// to Connections sits beside it as a glyph. The card's other states are in
// meeting-cards.stories.tsx.
const meta: Meta = {
  title: "Settings/You/Meetings/Calendar needs reconnecting",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const expired = {
  "GET /connectors": () =>
    jsonResponse({
      data: [{ ...bookingConnection, status: "reauth_required" }],
    }),
};

export const NeedsReconnect: Story = {
  render: bookingFrame(
    () => (
      <SavePageProvider>
        <MeetingCalendarCard profile={bookingProfile} />
        <PageSaveBar />
      </SavePageProvider>
    ),
    expired,
  ),
  play: async ({ canvasElement }) => {
    // state: the connection read has landed
    await within(canvasElement).findByRole("button", {
      name: en["scheduling.openConnections"],
    });
  },
};

export const NeedsReconnectPhone: Story = {
  ...NeedsReconnect,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
