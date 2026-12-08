// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { FocusCardSkeleton } from "./focuscard.skeleton";

const meta = {
  title: "Components/Layout and structure/Focus card skeleton",
  component: FocusCardSkeleton,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "48rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
} satisfies Meta<typeof FocusCardSkeleton>;
export default meta;

type Story = StoryObj<typeof meta>;

/** The card while its record is read: a bone in every line of the card's
 *  own blocks, under one slow sheen, and no light. */
export const Loading: Story = {
  play: async ({ canvasElement }) => {
    const card = canvasElement.querySelector(".focus-card-skeleton");
    await expect(card?.getAttribute("aria-busy")).toBe("true");
    await expect(canvasElement.textContent).toContain("Loading");
  },
};

/** On a phone the bones fold as the card does: the signals two by two. */
export const LoadingPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const LoadingDark: Story = { globals: { theme: "dark" } };
