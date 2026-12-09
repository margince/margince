// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, userEvent, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { StandingCitations } from "./standingcitations";

const meta: Meta<typeof StandingCitations> = {
  title: "Components/AI and provenance/Standing citations",
  component: StandingCitations,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "32rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof StandingCitations>;

const openMail = fn();

/** Two records a model's sentence rests on; one the reader may open. */
export const Cited: Story = {
  args: {
    citations: [
      { id: "mail", label: "Email · 25 Nov", onOpen: openMail },
      { id: "note", label: "Note · 2 Dec" },
    ],
  },
  play: async ({ canvasElement }) => {
    // state: the mail opens only on a press of its citation
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: "Email · 25 Nov" }),
    );
    await expect(openMail).toHaveBeenCalledOnce();
    await expect(
      canvas.queryByRole("button", { name: "Note · 2 Dec" }),
    ).toBeNull();
  },
};
