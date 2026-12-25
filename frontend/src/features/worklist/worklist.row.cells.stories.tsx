// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { WorkGroup } from "../../design-system/workrow";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import { WorklistRow } from "./worklist.row";

const meta: Meta<typeof WorklistRow> = {
  title: "Records/Worklist source availability",
  component: WorklistRow,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
      return (
        <StoryProviders>
          <WorkGroup heading="Now">
            <Story />
          </WorkGroup>
        </StoryProviders>
      );
    },
  ],
  args: {
    owner: "",
    item: row({
      source: "conversation_claim",
      title: "Send revised pricing",
      subject: { type: "activity", id: "private-source" },
      actions: ["open"],
    }),
  },
};
export default meta;
type Story = StoryObj<typeof WorklistRow>;
export const CounterpartyWithUnavailableEvidence: Story = {};
export const CounterpartyWithUnavailableEvidenceDark: Story = {
  globals: { theme: "dark" },
};
