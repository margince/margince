// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { InfoTip } from "./infotip";
import { ProbabilityRing } from "./probabilityring";

const meta: Meta<typeof InfoTip> = {
  title: "Components/Overlays and layering/Info tip",
  component: InfoTip,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof InfoTip>;

const REASON =
  "Margince lowered this from the 50% that the stage Proposal gives.";

function render() {
  return (
    <p>
      <ProbabilityRing percent={35} />{" "}
      <InfoTip label="Why this probability" text={REASON} />
    </p>
  );
}

/** Beside a deal's probability, raised from the keyboard. */
export const Focused: Story = {
  render,
  play: async () => {
    // state: the tip rises only while the mark holds focus or the pointer
    await userEvent.tab();
    await within(document.body).findByRole("tooltip");
  },
};

/** The same in the dark theme. */
export const FocusedDark: Story = { ...Focused, globals: { theme: "dark" } };
