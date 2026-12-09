// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { Button } from "../design-system/atoms";
import { LocaleProvider } from "../i18n";
import { StageChip } from "./stagechip";

// The stage in a record's head: a pill that reads as the status pills beside
// it. It opens the ladder in a panel, so moving the record is one press away.

const meta: Meta = {
  title: "Records/Stage chip",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function chip() {
  return (
    <LocaleProvider initial="en">
      <StageChip name="Stage" word="Negotiation">
        {(close) => (
          <div>
            <p>Qualification · Proposal · Negotiation · Won · Lost</p>
            <Button onClick={close}>Move to Won</Button>
          </div>
        )}
      </StageChip>
    </LocaleProvider>
  );
}

export const Closed: Story = { render: chip };

/** Pressed: the panel holds the ladder; a move puts the panel away first. */
export const Opened: Story = {
  render: chip,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the panel opens over the page and closes on a move
    const page = within(canvasElement.ownerDocument.body);
    const trigger = within(canvasElement).getByRole("button", {
      name: /Stage: Negotiation/,
    });
    await userEvent.click(trigger);
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
    await userEvent.click(page.getByRole("button", { name: "Move to Won" }));
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
  },
};
