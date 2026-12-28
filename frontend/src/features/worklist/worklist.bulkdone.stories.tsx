// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId, useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import {
  useWorklistPicks,
  WorklistBulkBar,
  WorklistSelect,
} from "./worklist.bulkdone";
import { row } from "./worklist.fixtures";

// Selection mode over the loaded queue. Select opens it, and Select all ticks
// every row that takes a box. Cancel leaves it with focus back on Select.

const queue = [
  row({ id: "t1", title: "Send the revised offer", actions: ["complete"] }),
  row({
    id: "t2",
    title: "Call back about the rollout",
    actions: ["complete"],
  }),
];

function Bar() {
  const selection = useWorklistPicks(queue, "today");
  return (
    <>
      <WorklistSelect selection={selection} />
      <WorklistBulkBar selection={selection} />
    </>
  );
}

const meta: Meta<typeof WorklistBulkBar> = {
  title: "Records/Worklist/Selection",
  component: WorklistBulkBar,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof WorklistBulkBar>;

export const SelectAndCancel: Story = {
  render: () => (
    <StoryProviders>
      <Bar />
    </StoryProviders>
  ),
};

function BarInDrawer() {
  const titleId = useId();
  const [open, setOpen] = useState(true);
  return (
    <Modal
      open={open}
      onClose={() => setOpen(false)}
      labelledBy={titleId}
      intent="drawer-reading"
    >
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          {englishCopy["brief.queue.title"]}
        </Heading>
      </DrawerHead>
      <DrawerBody>
        <Bar />
      </DrawerBody>
    </Modal>
  );
}

// Escape ends selection mode as Cancel does. The drawer stays, on Select.
export const EscapeInADrawer: Story = {
  render: () => (
    <StoryProviders>
      <BarInDrawer />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // browser: keys, Escape ends selection mode before it closes the drawer
    const drawer = within(
      await within(canvasElement.ownerDocument.body).findByRole("dialog", {
        name: englishCopy["brief.queue.title"],
      }),
    );
    const select = { name: englishCopy["worklist.bulk.select"] };
    await userEvent.click(await drawer.findByRole("button", select));
    await drawer.findByRole("button", {
      name: englishCopy["worklist.bulk.cancel"],
    });
    await userEvent.keyboard("{Escape}");
    await waitFor(() =>
      expect(drawer.getByRole("button", select)).toHaveFocus(),
    );
  },
};
