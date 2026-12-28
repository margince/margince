// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import {
  ApprovalFailureSeen,
  ApprovalRetry,
  NoticeAcknowledge,
} from "./worklist.acknowledge";
import { row } from "./worklist.fixtures";

const meta: Meta = {
  title: "Records/Worklist/Seen and retry",
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

const FAILED = row({ id: "approval-1", source: "failed_approval" });

/** An approved change that did not run: run it again, or say it was seen. */
export const AFailedApproval: Story = {
  render: () => (
    <>
      <ApprovalRetry item={FAILED} />
      <ApprovalFailureSeen item={FAILED} failedAt="2026-12-11T09:00:00Z" />
    </>
  ),
};

export const ANotice: Story = {
  render: () => <NoticeAcknowledge id="notice-1" />,
};
