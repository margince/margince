// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  ACTIVITY,
  presentation,
} from "../../testing/emailpresentation.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ConversationPanel } from "./worklist.pane.conversation";

// The email thread a worklist row is about, read in the row's own pane.

const READ = `GET /activities/${ACTIVITY}/email-presentation`;

const meta: Meta<typeof ConversationPanel> = {
  title: "Records/Worklist/Pane conversation",
  component: ConversationPanel,
  args: { activityId: ACTIVITY },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof ConversationPanel>;

const answering = (answer: () => Response | Promise<Response>) => () => {
  installFetchStub({ "GET /me": meRoute({}), [READ]: answer });
};

export const Read: Story = {
  beforeEach: answering(() => jsonResponse(presentation())),
};

export const Loading: Story = {
  beforeEach: answering(() => new Promise<Response>(() => undefined)),
};

export const Refused: Story = {
  beforeEach: answering(() =>
    jsonResponse({ title: "Forbidden", code: "permission_denied" }, 403),
  ),
};
