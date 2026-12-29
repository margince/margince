// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { NewProjectAction } from "./companyactions";

/** The company page's verb for a new project, for a reader who may create one. */
const meta: Meta<typeof NewProjectAction> = {
  title: "Records/Record 360/New project action",
  component: NewProjectAction,
  parameters: { layout: "padded" },
  args: { companyId: "o-1", companyName: "Brandt Automotive GmbH" },
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ project: ["read", "create"] }) });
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
type Story = StoryObj<typeof NewProjectAction>;

export const Button: Story = {};
