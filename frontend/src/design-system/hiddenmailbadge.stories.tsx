// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { HiddenMailBadge } from "./hiddenmailbadge";

const meta: Meta<typeof HiddenMailBadge> = {
  title: "Components/Labels/Hidden mail badge",
  component: HiddenMailBadge,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof HiddenMailBadge>;

const inLocale = (locale: "en" | "de" | "vi"): Story => ({
  render: () => (
    <LocaleProvider initial={locale}>
      <HiddenMailBadge />
    </LocaleProvider>
  ),
});

export const English: Story = inLocale("en");
export const German: Story = inLocale("de");
export const Vietnamese: Story = inLocale("vi");
export const Dark: Story = { ...English, globals: { theme: "dark" } };
