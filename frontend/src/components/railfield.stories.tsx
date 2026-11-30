// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { Rail } from "./railfield.testkit";

// A record's left column. A plain field or a choice opens a one-field dialog.
// A link keeps its action; its pill opens the edit form.

const meta: Meta = {
  title: "Records/Record 360/Rail field",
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

export const Editable: Story = {
  render: () => <Rail />,
};

export const EditableDark: Story = {
  render: () => <Rail />,
  globals: { theme: "dark" },
};

// A reader who may not edit sees the values plain, the link still a link.
export const ReadOnly: Story = {
  render: () => <Rail canEdit={false} />,
};

// A choice opens its dialog; the pick waits for Save.
export const ChoiceDialog: Story = {
  render: () => <Rail />,
  play: async ({ canvasElement }) => {
    // state: the dialog opens only on a press of the field's Change button
    const user = userEvent.setup();
    const canvas = within(canvasElement);
    await user.click(
      await canvas.findByRole("button", { name: /^Change Stage/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Stage" });
    await waitFor(() => expect(dialog).toBeVisible());
  },
};

// The link's own pill opens the edit form, never the link.
export const LinkFormDialog: Story = {
  render: () => <Rail />,
  play: async ({ canvasElement }) => {
    // state: the form opens only on a press of the link's Change pill
    const user = userEvent.setup();
    const canvas = within(canvasElement);
    await user.click(
      await canvas.findByRole("button", { name: /^Change Website/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Website" });
    await waitFor(() =>
      expect(
        within(dialog).getByDisplayValue("https://brandt.example/"),
      ).toBeVisible(),
    );
  },
};

export const LinkFormDialogPhone: Story = {
  ...LinkFormDialog,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
