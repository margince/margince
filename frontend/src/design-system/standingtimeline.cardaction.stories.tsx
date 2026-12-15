// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, within } from "storybook/test";
import { en } from "../i18n/en";
import { CardAction } from "./standingtimeline.cardaction";
import "./standingtimeline.css";
import "./standingtimeline.scales.css";

const meta = {
  title: "Components/Text and data display/Standing timeline card action",
  component: CardAction,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div style={{ maxWidth: "20rem" }}>
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof CardAction>;
export default meta;

type Story = StoryObj<typeof meta>;

const mark = {
  key: "meeting-1",
  at: "2026-12-15T13:00:00Z",
  precision: "instant",
  kind: "meeting",
  side: "theirs",
  what: "Meeting",
  title: "Pilot kickoff",
  when: "13:00",
  action: en["worklist.verb.open_meeting_brief"],
} as const;

const opened = fn();

/** The action's press runs the mark's handler. */
export const Opens: Story = {
  args: { mark: { ...mark, onOpen: opened }, owner: () => null },
  play: async ({ canvasElement }) => {
    // state: the action stands as one button under the card's text
    const action = within(canvasElement).getByRole("button", {
      name: en["worklist.verb.open_meeting_brief"],
    });
    await userEvent.click(action);
    await expect(opened).toHaveBeenCalledOnce();
  },
};

/** An action with a link and no handler goes to the link. */
export const Links: Story = {
  args: { mark: { ...mark, href: "#/deals/d1" }, owner: () => null },
  play: async ({ canvasElement }) => {
    // state: the action stands as a link to the record
    const action = within(canvasElement).getByRole("link", {
      name: en["worklist.verb.open_meeting_brief"],
    });
    await expect(action).toHaveAttribute("href", "/#/deals/d1");
  },
};
