// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { approvalRowSubject as approval } from "../../testing/approval-row-story";
import { StoryProviders } from "../../testing/story-utils";
import { CommitmentControlHelp } from "./approvalcontrolhelp";

// One line per control of a proposed promise, under its verbs.

const meta: Meta = {
  title: "Patterns/Commitment control help",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const PROMISE = approval({
  kind: "commitment_task",
  summary: "Send revised pricing",
  proposed_change: { summary: "Send revised pricing", party: "Theo" },
});

/** A pending promise names what each of its verbs does. */
export const Pending: Story = {
  render: () => (
    <StoryProviders>
      <CommitmentControlHelp approval={PROMISE} editing={false} />
    </StoryProviders>
  ),
};
