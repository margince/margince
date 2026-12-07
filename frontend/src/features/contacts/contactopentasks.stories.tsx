// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { withheld } from "./contactpage.fixtures";
import { ContactOpenTasks } from "./contactopentasks";
import "./contact360.css";

// The contact's other open tasks. With none it draws no card; withheld, it is
// one line that says so beside the way to the whole list.

const meta: Meta<typeof ContactOpenTasks> = {
  title: "Records/Contact 360/Open tasks",
  component: ContactOpenTasks,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: 420 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof ContactOpenTasks>;

export const Withheld: Story = {
  args: {
    view: {
      ...withheld,
      sections_omitted: [...withheld.sections_omitted, "next_steps"],
    },
    onAllTasks: () => undefined,
  },
};
