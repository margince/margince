// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HideMailAction } from "./hidemailaction";

// The verb that takes a noise thread out of the team's view and the AI.
// It is drawn under the visibility mark for a reader who may change the thread.

const meta: Meta = {
  title: "Records/Record 360/Hide mail",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const CanHide: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ activity: ["update"] }) });
    return (
      <StoryProviders>
        <HideMailAction threadKey="t1" eligible onHidden={() => {}} />
      </StoryProviders>
    );
  },
};
