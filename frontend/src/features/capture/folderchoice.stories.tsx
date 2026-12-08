// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { FolderChoice } from "./folderchoice";

const FOLDERS = [
  { id: "f-archive", path: "Archive", message_count: 12400 },
  { id: "f-acme", path: "Inbox/Acme", message_count: 310 },
  { id: "f-private", path: "Inbox/Private", message_count: 42 },
];

const meta: Meta<typeof FolderChoice> = {
  title: "Settings/You/Connections/Folder choice",
  component: FolderChoice,
  args: {
    folders: FOLDERS,
    picked: ["f-acme"],
    disabled: false,
    onChange: () => {},
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: 560 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof FolderChoice>;

// One folder ticked, the others offered with their sizes.
export const OneTicked: Story = {};

// The same choice in dark, where the checkbox and its label sit on the panel ground.
export const OneTickedDark: Story = { globals: { theme: "dark" } };

// While a run is starting the choice stays visible but cannot change.
export const Locked: Story = { args: { disabled: true } };
