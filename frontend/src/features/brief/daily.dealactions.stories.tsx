// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dealRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealGo, DealName } from "./daily.dealactions";

const meta: Meta = {
  title: "Shell/Home/Deal actions",
  parameters: { layout: "padded" },
};
export default meta;

const renewal = dealRow("deal-1", "act_now", {
  name: "Renewal offer",
  action: {
    kind: "open_task",
    task_id: "task-1",
    task_subject: "Check who received the offer",
    label: { verb: "Follow up" },
    follow_up_move: {
      action: "none",
      task_id: "task-1",
      blocker: "ambiguous_recipient",
    },
  },
});

export const SeveralRecipients: StoryObj = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "update"], deal: ["read"] }),
    });
    return (
      <StoryProviders>
        <DealName row={renewal} check={false} />
        <DealGo row={renewal} check={false} />
      </StoryProviders>
    );
  },
};
