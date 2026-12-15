// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Row } from "./stack";
import { StateDot, StateGlyph } from "./statedot";

// Each state's dot, and the printed mark a front page sets instead, beside the
// word that says it without colour.
const meta: Meta<typeof StateDot> = {
  title: "Components/Status indicators/State dot",
  component: StateDot,
};
export default meta;

type Story = StoryObj<typeof StateDot>;

const MARKS = [
  "act_now",
  "suggested",
  "review",
  "waiting",
  "scheduled",
] as const;

function AllMarks() {
  return (
    <Row gap="6">
      {MARKS.map((mark) => (
        <Row key={mark} gap="2">
          <StateDot mark={mark} />
          <StateGlyph mark={mark} />
          {mark}
        </Row>
      ))}
    </Row>
  );
}

export const Default: Story = { render: () => <AllMarks /> };

export const Dark: Story = { ...Default, globals: { theme: "dark" } };
