// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { useTaskUpdate } from "../../components/taskwrite";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { type SnoozableTask, TaskSnoozeMenu } from "./tasksnoozemenu";

const meta: Meta<typeof TaskSnoozeMenu> = {
  title: "Records/Tasks/Snooze menu",
  component: TaskSnoozeMenu,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof TaskSnoozeMenu>;

const dated: SnoozableTask = {
  id: "t-1",
  subject: "Send Dana the signed renewal",
  version: 3,
  due_at: "2026-08-10T21:59:59Z",
  due_has_time: false,
};

function Menu({ task }: Readonly<{ task: SnoozableTask }>) {
  const update = useTaskUpdate([]);
  return (
    <TaskSnoozeMenu task={task} update={update} onPick={() => undefined} />
  );
}

const opened: Story["play"] = async ({ canvasElement }) => {
  // state: three ways to move the task stand in the menu
  const user = userEvent.setup();
  await user.click(within(canvasElement).getByRole("button"));
  const page = within(canvasElement.ownerDocument.body);
  await expect(
    page.getByRole("button", { name: en["tasks.snoozeTo.pick"] }),
  ).toBeVisible();
};

export const Dated: Story = {
  render: () => (
    <StoryProviders>
      <Menu task={dated} />
    </StoryProviders>
  ),
  play: opened,
};

export const Undated: Story = {
  render: () => (
    <StoryProviders>
      <Menu task={{ ...dated, due_at: null }} />
    </StoryProviders>
  ),
  play: opened,
};
