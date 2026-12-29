// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { bundle } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ApprovalBundleReview } from "./worklist.bundle";

const [first] = bundle;
if (!first) throw new Error("the bundle fixture holds no approval");

/** The decisions one act staged together, as the approval drawer draws them. */
const meta: Meta<typeof ApprovalBundleReview> = {
  title: "Patterns/Decision bundle",
  component: ApprovalBundleReview,
  parameters: { layout: "padded" },
  args: { approval: first },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /approvals": () =>
        jsonResponse({ data: bundle, page: { has_more: false } }),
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
type Story = StoryObj<typeof ApprovalBundleReview>;

export const Pending: Story = {};
