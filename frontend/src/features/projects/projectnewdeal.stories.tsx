// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { project, project360 } from "../../testing/projects.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectNewDeal } from "./projectnewdeal";

const pipeline = {
  id: "p-1",
  name: "Sales",
  is_default: true,
  position: 0,
  stages: [
    {
      id: "s-1",
      pipeline_id: "p-1",
      name: "Qualifying",
      position: 0,
      semantic: "open",
      win_probability: 20,
    },
  ],
};

/** The verb that opens a deal on a project's customer. */
const meta: Meta<typeof ProjectNewDeal> = {
  title: "Records/Project 360/New deal",
  component: ProjectNewDeal,
  parameters: { layout: "padded" },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "create"], pipeline: ["read"] }),
      "GET /pipelines": () =>
        jsonResponse({
          data: [pipeline],
          page: { has_more: false, next_cursor: null },
        }),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof ProjectNewDeal>;

export const ForTheCustomer: Story = {
  args: { view: project360({ project: project({ company_id: "o-1" }) }) },
};
/** Without a customer the reader is told what is missing. */
export const NoCustomer: Story = {
  args: { view: project360({ project: project({ company_id: undefined }) }) },
};
