// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ProblemError } from "../lib/problem";
import { StoryProviders } from "../testing/story-utils";
import { ReadFailure } from "./listqueryfailure";

// What a record list says in its body when its read fails, by what the reader
// can do about it.
const meta: Meta<typeof ReadFailure> = {
  title: "Patterns/List read failure",
  component: ReadFailure,
  parameters: { layout: "padded" },
  args: {
    unit: "contacts",
    error: new ProblemError({ status: 500, request_id: "req-123" }),
    onClearDials: () => undefined,
    onRetry: () => undefined,
  },
  render: (args) => (
    <StoryProviders>
      <ReadFailure {...args} />
    </StoryProviders>
  ),
};
export default meta;

type Story = StoryObj<typeof ReadFailure>;

/** The server failed: what did not load, its reference and Retry. */
export const Failed: Story = { args: { kind: "failed" } };

/** The server refused the list's own filters: Clear filters, not Retry. */
export const RefusedDials: Story = {
  args: {
    kind: "dials",
    error: new ProblemError({ status: 422, code: "validation_error" }),
  },
};

/** The role may not read the list: the sentence alone, with no verb. */
export const Withheld: Story = {
  args: {
    kind: "withheld",
    error: new ProblemError({ status: 403, code: "permission_denied" }),
  },
};
