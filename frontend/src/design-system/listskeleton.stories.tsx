// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { ListSkeleton } from "./listskeleton";

const meta = {
  title: "Components/Layout and structure/List skeleton",
  component: ListSkeleton,
  parameters: { layout: "padded" },
  args: { title: "Contacts", label: "Loading contacts" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
} satisfies Meta<typeof ListSkeleton>;
export default meta;

type Story = StoryObj<typeof meta>;

/** A list page while its code loads: the head, the toolbar's place, and rows. */
export const Loading: Story = {};

export const LoadingPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const LoadingDark: Story = { globals: { theme: "dark" } };
