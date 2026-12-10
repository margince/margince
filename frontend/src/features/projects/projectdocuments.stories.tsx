// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { project360 } from "../../testing/projects.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectDocuments } from "./projectdocuments";

// The files under a project, newest first, in the drawer its Contracts card
// opens. An editor may add one; a read-only reader sees the list alone.

const meta = {
  title: "Records/Project 360/Documents",
  component: ProjectDocuments,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ project: ["read", "update"] }) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: { view: project360(), readOnly: false },
} satisfies Meta<typeof ProjectDocuments>;
export default meta;
type Story = StoryObj<typeof meta>;

export const NoneForAnEditor: Story = {};

export const NoneReadOnly: Story = { args: { readOnly: true } };

// A project whose documents the read could not bring back.
export const Unavailable: Story = {
  args: { view: project360({ documents: undefined }) },
};
