// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { DialogCancel } from "./dialogcancel";
import { Heading } from "./heading";
import { Modal } from "./modal";

function InDialog({ held = false }: Readonly<{ held?: boolean }>) {
  return (
    <Modal
      open
      onClose={() => undefined}
      labelledBy="dialog-cancel-title"
      intent="form"
      closeDisabled={held}
    >
      <Heading size="large" id="dialog-cancel-title" className="modal-title">
        Rename view
      </Heading>
      <div className="actions">
        <DialogCancel variant="ghost" onClose={() => undefined} disabled={held}>
          Cancel
        </DialogCancel>
        <Button variant="primary" pending={held}>
          Save
        </Button>
      </div>
    </Modal>
  );
}

const meta: Meta<typeof DialogCancel> = {
  title: "Components/Overlays and layering/Dialog cancel",
  component: DialogCancel,
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof DialogCancel>;

export const InADialog: Story = { render: () => <InDialog /> };

export const InADialogDark: Story = {
  ...InADialog,
  globals: { theme: "dark" },
};

export const WriteOut: Story = { render: () => <InDialog held /> };

export const OutsideADialog: Story = {
  args: { onClose: () => undefined, children: "Cancel" },
};
