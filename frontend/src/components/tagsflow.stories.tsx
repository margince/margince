// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { Page } from "./tagsflow.testkit";

// A record's Tags row reads its tags; its section's Edit opens their own editor.

const meta: Meta = {
  title: "Records/Record 360/Tags flow",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 340 }}>
        <Story />
      </div>
    ),
  ],
};
export default meta;
type Story = StoryObj;

export const OpensTheEditor: Story = {
  name: "Edit opens the tag editor",
  render: () => <Page grant={["read", "update"]} />,
  play: async ({ canvasElement }) => {
    // state: the editor opens only on a press of the section's Edit
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Edit Registration" }),
    );
    const editor = await screen.findByRole("dialog", { name: "Tags" });
    await waitFor(() => expect(editor).toBeVisible());
  },
};

export const OpensTheEditorPhone: Story = {
  ...OpensTheEditor,
  tags: ["uat-phone"],
};

// A reader who may not change the record reads the tags and gets no Edit.
export const Reader: Story = {
  name: "No Edit for a reader",
  render: () => <Page grant={["read"]} />,
};

export const Withheld: Story = {
  name: "Withheld tags say so",
  render: () => <Page grant={["read"]} tags={{ data: [], withheld: true }} />,
};
