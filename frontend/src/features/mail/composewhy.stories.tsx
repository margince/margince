// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { CommunicationContext } from "../../lib/compose-context";
import { StoryProviders } from "../../testing/story-utils";
import type { MissingField } from "./composesend";
import { ComposeWhy } from "./composewhy";

// ComposeWhy is controlled; the story holds its pick so choosing one redraws the strip.
function Strip({
  initial,
  flagged,
  canRecord,
  metInPerson = false,
}: Readonly<{
  initial: CommunicationContext | "";
  flagged?: boolean;
  canRecord: boolean;
  metInPerson?: boolean;
}>) {
  const [context, setContext] = useState(initial);
  const [on, setOn] = useState(metInPerson);
  return (
    <ComposeWhy
      anchorActivity={undefined}
      anchorPending={false}
      needsReason={false}
      flagged={new Set<MissingField>(flagged ? ["context"] : [])}
      context={context}
      onContextChange={setContext}
      meeting={{ on, setOn, canRecord, failed: false, refusal: null }}
    />
  );
}

const meta: Meta<typeof Strip> = {
  title: "Patterns/Compose mail/Why strip",
  component: Strip,
  args: { initial: "", canRecord: false },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: "40rem" }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof Strip>;

/** Nothing picked yet: the warning says what is missing and why it matters. */
export const Unanswered: Story = {};

/** Send pressed with no answer: the pick names itself as the missing field. */
export const Flagged: Story = { args: { flagged: true } };

/** A pick says what it does to the message. */
export const Answered: Story = { args: { initial: "marketing" } };

/** "Met in person" is offered only where a meeting can be noted. */
export const MetInPerson: Story = {
  args: { canRecord: true, metInPerson: true },
};

export const UnansweredDark: Story = {
  ...Unanswered,
  globals: { theme: "dark" },
};
