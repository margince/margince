// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { SaidLine } from "./saidline";

const meta: Meta<typeof SaidLine> = {
  title: "Patterns/Said line",
  component: SaidLine,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxInlineSize: 360 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof SaidLine>;

const read =
  "The buyer meets the board on Thursday and needs the revised terms before then.";

export const RuleWritten: Story = {
  args: { said: { text: "The last exchange was yesterday.", voice: false } },
};

export const ModelWritten: Story = {
  args: { said: { text: read, voice: true } },
};

/** The task's own title leads the model's words and stays plain. */
export const ModelWrittenOnATask: Story = {
  args: {
    said: { text: read, voice: true, before: "Send the revised terms" },
    inline: true,
  },
};

export const ModelWrittenOnATaskDark: Story = {
  ...ModelWrittenOnATask,
  globals: { theme: "dark" },
};
