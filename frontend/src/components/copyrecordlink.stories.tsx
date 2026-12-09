// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import {
  holdClipboard,
  stubClipboard,
} from "../../design-system/clipboard-testing";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { CopyRecordLink } from "./copyrecordlink";

// The menu row every record page's More menu carries. Its answer is a toast,
// because the menu closes on the press.

const meta: Meta<typeof CopyRecordLink> = {
  title: "Patterns/Copy record link",
  component: CopyRecordLink,
  parameters: { layout: "padded" },
  args: {
    route: { screen: "companies", id: "01a00000-0000-7000-8000-000000000004" },
  },
  render: (args) => (
    <StoryProviders>
      <ToastProvider>
        <CopyRecordLink {...args} />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof CopyRecordLink>;

export const Idle: Story = {};

export const Copied: Story = {
  play: async ({ canvasElement }) => {
    // state: the toast shows only after a press whose write the clipboard took.
    const clipboard = stubClipboard("accepts");
    try {
      await userEvent.click(
        within(canvasElement).getByRole("button", {
          name: englishCopy["record.copyLink"],
        }),
      );
      await screen.findByText(englishCopy["record.linkCopied"]);
    } finally {
      clipboard.restore();
    }
  },
};

export const Refused: Story = {
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after a press the missing clipboard refuses.
    const browserClipboard = holdClipboard();
    const clipboard = stubClipboard("absent");
    try {
      await userEvent.click(
        within(canvasElement).getByRole("button", {
          name: englishCopy["record.copyLink"],
        }),
      );
      await screen.findByText(englishCopy["record.copyLinkFailed"]);
    } finally {
      clipboard.restore();
      browserClipboard();
    }
  },
};
