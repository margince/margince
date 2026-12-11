// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import { Panel, PanelBody } from "../design-system/panel";
import { OpenSourceProvider } from "../lib/opensource";
import { StoryProviders } from "../testing/story-utils";
import { HandSentDelivery } from "./handsentdelivery";

const meta: Meta<typeof HandSentDelivery> = {
  title: "Patterns/Hand-sent delivery",
  component: HandSentDelivery,
  decorators: [
    (Story) => (
      <StoryProviders>
        <OpenSourceProvider openSource={fn()}>
          <Panel>
            <PanelBody>
              <Story />
            </PanelBody>
          </Panel>
        </OpenSourceProvider>
      </StoryProviders>
    ),
  ],
  args: {
    activityId: "original",
    delivery: {
      state: "parked",
      reason_code: "sent_by_hand",
      sent_by_hand_activity_id: "captured",
      sent_by_hand_provider: "gmail",
      sent_by_hand_at: "2026-06-04T08:00:00Z",
      can_retry_delivery: true,
    },
  },
};
export default meta;
type Story = StoryObj<typeof meta>;
export const OwnMessage: Story = {};
export const ReadOnly: Story = {
  args: {
    delivery: {
      ...meta.args?.delivery,
      state: "parked",
      reason_code: "sent_by_hand",
      can_retry_delivery: false,
    },
  },
};
export const CapturedCopyWithheld: Story = {
  args: {
    delivery: {
      state: "parked",
      reason_code: "sent_by_hand",
      can_retry_delivery: false,
    },
  },
};
