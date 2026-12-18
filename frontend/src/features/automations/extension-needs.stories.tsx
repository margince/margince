// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { FactList } from "../../design-system/factlist";
import { useT } from "../../i18n";
import { StoryProviders } from "../../testing/story-utils";
import { borrowedFacts } from "./extension-needs";

// What a unit borrows from the core, as the "What this unit adds" list shows it.
// A unit with a counterparty hook and a unit with only a recap hook read
// different things, and the list says which.
function Facts({ recapOnly }: Readonly<{ recapOnly: boolean }>) {
  const t = useT();
  const chat_hooks = recapOnly
    ? {
        counterparty: false,
        recap: true,
        reads: ["recap_record", "recap_note"] as (
          | "recap_record"
          | "recap_note"
        )[],
        text_characters: 2000,
        reasons: ["known_vendor"],
      }
    : {
        counterparty: true,
        recap: false,
        reads: ["provider", "channel", "sender", "text"] as (
          | "provider"
          | "channel"
          | "sender"
          | "text"
        )[],
        text_characters: 2000,
        reasons: ["known_vendor"],
      };
  return (
    <StoryProviders>
      <FactList facts={borrowedFacts({ chat_hooks }, t)} />
    </StoryProviders>
  );
}

const meta: Meta<typeof Facts> = {
  title: "Settings/System/Extensions/Chat hook reads",
  component: Facts,
};
export default meta;
type Story = StoryObj<typeof Facts>;

export const CounterpartyHook: Story = {
  args: { recapOnly: false },
  play: async ({ canvasElement }) => {
    const view = within(canvasElement);
    await expect(
      await view.findByText("The first 2,000 characters of the text"),
    ).toBeVisible();
  },
};

export const RecapOnlyHook: Story = {
  args: { recapOnly: true },
  play: async ({ canvasElement }) => {
    const view = within(canvasElement);
    await expect(await view.findByText("The recap note so far")).toBeVisible();
    await expect(view.queryByText("The sender’s name")).toBeNull();
  },
};
