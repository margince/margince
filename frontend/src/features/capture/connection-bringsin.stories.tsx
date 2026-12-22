// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { ProblemError } from "../../lib/problem";
import { StoryProviders } from "../../testing/story-utils";
import { BringsInDialog } from "./connection-bringsin";

const meta: Meta<typeof BringsInDialog> = {
  title: "Settings/You/Connections/Change what it brings in",
  component: BringsInDialog,
  args: {
    open: true,
    onClose: () => undefined,
    onSave: () => undefined,
    accountName: "admin@demo.test",
    vendorName: "Google",
    present: ["mail", "calendar"],
    pending: false,
    error: null,
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof BringsInDialog>;

export const BothBroughtIn: Story = {};

export const BothBroughtInDark: Story = { globals: { theme: "dark" } };

export const MailOnly: Story = { args: { present: ["mail"] } };

const addCalendar: Story["play"] = async () => {
  // state: the vendor button and note appear only once a service is ticked
  const dialog = within(await within(document.body).findByRole("dialog"));
  await userEvent.click(dialog.getByRole("checkbox", { name: /calendar/i }));
  await dialog.findByRole("button", { name: "Continue to Google" });
};

export const AddingCalendar: Story = {
  args: { present: ["mail"] },
  play: addCalendar,
};

export const LeavingForTheVendor: Story = {
  args: { present: ["mail"], pending: true },
};

export const Refused: Story = {
  args: {
    present: ["mail"],
    error: new ProblemError({
      title: "Forbidden",
      status: 403,
      code: "permission_denied",
      detail: "This seat may not change the connection.",
    }),
  },
  play: addCalendar,
};
