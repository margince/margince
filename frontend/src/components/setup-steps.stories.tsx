// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import type { SetupStep } from "../lib/setup-checklist";
import { StoryProviders } from "../testing/story-utils";
import { PermissionsLink, SetupSteps } from "./setup-steps";

// The setup steps as the top bar reminder and the settings home draw them:
// mail and calendar as one step speaking for the open half, then the note on
// what Margince reads and writes.

function step(fields: Partial<SetupStep> & Pick<SetupStep, "id">): SetupStep {
  return {
    state: "open",
    page: "connections",
    blocked: false,
    later: false,
    reason: null,
    account: null,
    ...fields,
  };
}

const NEEDED: readonly SetupStep[] = [
  step({ id: "model", page: "models", state: "done" }),
  step({
    id: "connect",
    state: "current",
    reason: "skipped",
    connect: { part: "calendar", withCalendar: true },
  }),
  step({ id: "region", page: "account" }),
  step({ id: "ai", page: "agents" }),
];

const meta: Meta<typeof SetupSteps> = {
  title: "Shell/Setup steps",
  component: SetupSteps,
  parameters: { layout: "padded" },
  render: () => (
    <StoryProviders>
      <SetupSteps steps={NEEDED} count={{ done: 1, total: NEEDED.length }} />
      <PermissionsLink />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof SetupSteps>;

export const NeededSteps: Story = {};
export const NeededStepsDark: Story = {
  ...NeededSteps,
  globals: { theme: "dark" },
};

// The note the old "See what Margince may do" step opened, one press away.
export const PermissionsNote: Story = {
  play: async () => {
    // state: the dialog opens only by a press on the link
    await userEvent.click(
      await screen.findByRole("button", {
        name: englishCopy["setup.permissions.title"],
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["setup.permissions.title"],
    });
    await expect(within(dialog).getAllByRole("listitem")).toHaveLength(3);
  },
};
