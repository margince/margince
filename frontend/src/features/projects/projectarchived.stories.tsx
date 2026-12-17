// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { Project } from "../../components/projectform";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ArchivedProjectPage } from "./projectarchived";

// An archived project, drawn from its row because the server refuses its 360.
// Its head states the archive, the phase it stopped in and its key, and
// offers no control: nothing in the pill row opens.
const meta = {
  title: "Records/Project 360/Archived",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj;

const project: Project = {
  id: "proj-1",
  name: "Pallet Handling Programme",
  key: "PAL-4",
  phase: "delivering",
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-09-01T08:00:00Z",
  archived_at: "2026-09-01T08:00:00Z",
  version: 5,
  owner_id: null,
};

function Page() {
  installFetchStub({ "GET /me": meRoute({}) });
  return (
    <StoryProviders>
      <ArchivedProjectPage project={project} />
    </StoryProviders>
  );
}

export const Archived: Story = {
  render: () => <Page />,
  play: async ({ canvasElement }) => {
    // state: the pills draw once the stubbed /me read answers
    const pills = await within(canvasElement).findByText("PAL-4");
    const row = pills.closest(".record-split-pills");
    await expect(row?.querySelector("button")).toBeNull();
    await expect(pills.closest(".badge-category")).not.toBeNull();
  },
};

export const ArchivedOnPhone: Story = {
  name: "Archived · on a phone",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Page />,
};
