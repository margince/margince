// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { StoryProviders } from "../testing/story-utils";
import { ActivityBodyField } from "./activitybodyfield";

// An activity's body: the rich editor, or a plain box for a transcript. Both
// open at three lines, grow with the text and scroll past fifteen.

function BodyDemo({
  transcript = false,
  initial = "",
}: Readonly<{ transcript?: boolean; initial?: string }>) {
  const [value, setValue] = useState(initial);
  return (
    <StoryProviders>
      <div className="form-stack" style={{ maxWidth: "36rem" }}>
        <ActivityBodyField
          label={transcript ? "Transcript" : "Details"}
          transcript={transcript}
          value={value}
          onChange={setValue}
        />
      </div>
    </StoryProviders>
  );
}

const LONG = Array.from(
  { length: 40 },
  (_, at) => `Line ${at + 1} of the notes`,
).join("\n");

const meta = {
  title: "Patterns/Activity details field",
  component: BodyDemo,
} satisfies Meta<typeof BodyDemo>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Empty: Story = {};

export const LongText: Story = { args: { initial: LONG } };

export const Transcript: Story = { args: { transcript: true, initial: LONG } };

export const Phone: Story = {
  args: { initial: LONG },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
