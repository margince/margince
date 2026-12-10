// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { jsonResponse } from "../testing/story-utils";
import { Served } from "./tagspanel.testkit";

// Taking a tag off a record runs at once, with the toast's Undo as the way
// back. The panel's read states are in tagspanel.states.stories.tsx.

const meta: Meta = {
  title: "Records/Record 360/Tag removal",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const pressRemove: Story["play"] = async ({ canvasElement }) => {
  const user = userEvent.setup();
  await user.click(
    await within(canvasElement).findByRole("button", {
      name: "Remove Key Account",
    }),
  );
};

async function undoInToast() {
  const undo = await within(document.body).findByRole("button", {
    name: "Undo",
  });
  await waitFor(() => expect(undo).toBeVisible());
  return undo;
}

/** The cross takes the tag off at once and the toast offers Undo. */
export const RemovedWithUndo: Story = {
  render: () => <Served />,
  play: async (context) => {
    // state: the Undo toast shows only after the cross is pressed
    await pressRemove(context);
    await undoInToast();
  },
};

/** A retired tag cannot be put back, so its removal offers no Undo. */
export const RetiredTagRemoved: Story = {
  render: () => <Served retired />,
  play: async (context) => {
    // state: the removal notice shows only after the cross is pressed
    await pressRemove(context);
    const said = await within(document.body).findByText(
      "Key Account removed from this record",
    );
    await waitFor(() => expect(said).toBeVisible());
  },
};

/** An Undo the server refuses stays on screen as a danger toast. */
export const UndoRefused: Story = {
  render: () => (
    <Served
      restore={() =>
        jsonResponse(
          { detail: "Key Account was applied to this record again since." },
          409,
        )
      }
    />
  ),
  play: async (context) => {
    // state: the refusal toast shows only after the cross and then Undo are pressed
    await pressRemove(context);
    const user = userEvent.setup();
    await user.click(await undoInToast());
    const close = await within(document.body).findByRole("button", {
      name: "Close",
    });
    await waitFor(() => expect(close).toBeVisible());
    await waitFor(() =>
      expect(
        within(document.body).getByText(
          "Key Account was applied to this record again since.",
        ),
      ).toBeVisible(),
    );
  },
};

/** Who applied the tag and when, on the tag itself, raised by focus. */
export const Provenance: Story = {
  render: () => <Served />,
  play: async ({ canvasElement }) => {
    // state: the tooltip shows only while the tag's link holds focus
    const link = await within(canvasElement).findByRole("link", {
      name: /Key Account/,
    });
    link.focus();
    await within(document.body).findByRole("tooltip");
  },
};

/** On a phone the cross stays drawn, since there is no hover to grow it. */
export const Phone: Story = {
  ...RemovedWithUndo,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
