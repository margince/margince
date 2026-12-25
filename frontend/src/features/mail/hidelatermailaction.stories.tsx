// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HideLaterMailAction } from "./hidelatermailaction";

// The verb under an open email that makes a standing rule for its sender. It is
// drawn for mail that came in through the reader's own mailbox.

const meta: Meta = {
  title: "Records/Record 360/Hide later mail",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const FromAnInboundEmail: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["update"] }) });
    return (
      <StoryProviders>
        <HideLaterMailAction
          presentation={{
            access: {
              content_state: "available",
              display_status: "team",
              can_change: true,
              change_mode: "thread_contribution",
            },
            summary: {
              activity_id: "01a05500-0000-7000-8000-0000000000a1",
              occurred_at: "2026-09-01T09:15:00Z",
              occurred_precision: "instant",
              version: 1,
              display_status: "team",
              move: "none",
              attachment_count: 0,
              direction: "inbound",
            },
            from: [{ address: "newsletter@updates.example.com" }],
          }}
        />
      </StoryProviders>
    );
  },
};
