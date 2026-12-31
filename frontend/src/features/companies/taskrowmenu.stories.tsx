// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { TaskRowMenu } from "./taskrowmenu";

const meta: Meta<typeof TaskRowMenu> = {
  title: "Records/Tasks/Row menu",
  component: TaskRowMenu,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof TaskRowMenu>;

export const Opened: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["read", "update"] }) });
    return (
      <StoryProviders>
        <TaskRowMenu
          task={{ id: "t-1", subject: "Send Dana the signed renewal" }}
          refresh={[]}
          onHandOver={() => undefined}
          onOpen={() => undefined}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: a task the reader does not hold offers no reminder
    const user = userEvent.setup();
    await user.click(within(canvasElement).getByRole("button"));
    const page = within(canvasElement.ownerDocument.body);
    await expect(
      page.getByRole("button", { name: en["tasks.handOver"] }),
    ).toBeVisible();
    await expect(
      page.queryByRole("button", { name: en["tasks.remind.menu"] }),
    ).toBeNull();
  },
};
