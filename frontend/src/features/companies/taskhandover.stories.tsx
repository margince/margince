// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { TaskHandOver } from "./taskhandover";

const meta: Meta<typeof TaskHandOver> = {
  title: "Records/Tasks/Hand over",
  component: TaskHandOver,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof TaskHandOver>;

const roster = () =>
  jsonResponse({
    data: [
      { id: "u-1", display_name: "Demo Admin", is_agent: false },
      { id: "u-2", display_name: "Rep One", is_agent: false },
    ],
    page: { has_more: false, next_cursor: null },
  });

export const PickAColleague: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"] }),
      "GET /users": roster,
    });
    return (
      <StoryProviders>
        <TaskHandOver
          task={{ id: "t-1", version: 3, assigneeId: "u-1" }}
          records={[]}
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the colleague who holds the task is not offered it again
    const user = userEvent.setup();
    await user.click(
      within(canvasElement).getByRole("combobox", {
        name: en["worklist.manager.reassignTo"],
      }),
    );
    const page = within(canvasElement.ownerDocument.body);
    const offered = await page.findByRole("option", { name: /Rep One/ });
    // The list fades in, so its first frame is not visible yet.
    await waitFor(() => expect(offered).toBeVisible());
    await expect(page.queryByRole("option", { name: /Demo Admin/ })).toBeNull();
  },
};
