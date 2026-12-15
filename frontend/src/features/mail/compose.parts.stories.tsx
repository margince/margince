// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { ReplyQuote } from "./compose.parts";

const meta: Meta<typeof ReplyQuote> = {
  title: "Patterns/Compose mail/Original email",
  component: ReplyQuote,
  args: {
    message: {
      id: "original",
      kind: "email",
      is_done: false,
      offers_email: true,
      occurred_at: "2026-09-01T09:00:00Z",
      occurred_precision: "instant",
      direction: "inbound",
      subject: "Scope confirmation",
      body: "Please confirm the implementation scope before Friday.",
      source: "manual",
      captured_by: "human:reader",
      created_at: "2026-09-01T09:00:00Z",
      updated_at: "2026-09-01T09:00:00Z",
      version: 1,
    },
  },
};
export default meta;
type Story = StoryObj<typeof ReplyQuote>;
export const Closed: Story = {};
export const Open: Story = {
  play: async ({ canvasElement }) => {
    // state: the original opens only from its link
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByText(en["compose.selectedShow"]));
    await expect(canvas.getByText(en["compose.selectedHide"])).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    await expect(
      canvas.getByText(
        "Please confirm the implementation scope before Friday.",
      ),
    ).toBeVisible();
  },
};
