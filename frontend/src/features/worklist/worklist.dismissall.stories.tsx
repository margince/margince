// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { ToastProvider } from "../../design-system/toast";
import { taskRow } from "../../testing/brief.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { QuietDismissAll } from "./worklist.dismissall";

const quiet = (id: string) => ({
  ...taskRow(id, `Contact ${id}`),
  source: "relationship_decay" as const,
  actions: ["open" as const, "dismiss" as const],
});

const meta: Meta = {
  title: "Worklist/Dismiss all",
  decorators: [
    (Story) => (
      <StoryProviders>
        <ToastProvider>
          <Story />
        </ToastProvider>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

/** Two quiet relationships are listed, so one button sets both aside. */
export const TwoQuietRows: Story = {
  render: () => <QuietDismissAll rows={[quiet("a"), quiet("b")]} />,
  play: async ({ canvasElement }) => {
    await expect(
      await within(canvasElement).findByRole("button"),
    ).toBeVisible();
  },
};

/** One row has its own verb, so the button is not drawn. */
export const OneQuietRow: Story = {
  render: () => <QuietDismissAll rows={[quiet("a")]} />,
  play: async ({ canvasElement }) => {
    await expect(within(canvasElement).queryByRole("button")).toBeNull();
  },
};
