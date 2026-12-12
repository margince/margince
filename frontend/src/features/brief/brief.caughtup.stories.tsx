// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Heading } from "../../design-system/heading";
import { readingsDay } from "../../testing/brief.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { CaughtUp } from "./brief.caughtup";
import { HorizonCard } from "./brief.horizon";

const meta: Meta = {
  title: "Shell/Home/Caught up",
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ padding: "var(--space-6)" }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

// A clear day says when Margince last checked.
export const CheckedAt: Story = {
  render: () => <CaughtUp asOf="2026-09-13T07:42:00Z" />,
};

// The head already says when the brief was prepared, so the line names no time.
export const UnderPreparedBrief: Story = {
  render: () => <CaughtUp asOf="2026-09-13T07:42:00Z" untimed />,
};

// In Home's card the clear day is the headline, and the rail shows no figure.
export const InHorizonCard: Story = {
  render: () => (
    <HorizonCard
      day={readingsDay({}, [])}
      head={<Heading size="xlarge">Good morning, Mira</Heading>}
      focus={<CaughtUp asOf="2026-09-13T07:42:00Z" />}
    />
  ),
};
