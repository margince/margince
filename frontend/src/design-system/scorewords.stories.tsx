// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ReadOnlyValue } from "./readonlyvalue";
import { ScoreWords } from "./scorewords";

const meta: Meta<typeof ScoreWords> = {
  title: "Components/Text and data display/Score words",
  component: ScoreWords,
  parameters: { layout: "padded" },
};
export default meta;

const reason = "Fit · Decision-maker title";

function Looks() {
  return (
    <div style={{ display: "flex", gap: "var(--space-6)", flexWrap: "wrap" }}>
      <ReadOnlyValue reason={reason}>
        <ScoreWords percent={39} figure="39" after="of 100">
          Potential
        </ScoreWords>
      </ReadOnlyValue>
      <ReadOnlyValue reason={reason}>
        <ScoreWords percent={70} figure="70%">
          Chance
        </ScoreWords>
      </ReadOnlyValue>
      <ReadOnlyValue reason={reason}>
        <ScoreWords percent={70} figure="70%" meter>
          Win probability
        </ScoreWords>
      </ReadOnlyValue>
      <ReadOnlyValue reason={reason}>
        <ScoreWords percent={0} figure="0%" meter>
          Win probability
        </ScoreWords>
      </ReadOnlyValue>
    </div>
  );
}

// What it counts to, the figure alone, and the thin line of the first story.
export const AllLooks: StoryObj = { render: () => <Looks /> };
export const AllLooksDark: StoryObj = {
  globals: { theme: "dark" },
  render: () => <Looks />,
};
