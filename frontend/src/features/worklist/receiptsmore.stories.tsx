// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { useHandledForYou } from "../../lib/handled";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ReceiptsMore } from "./receiptsmore";

// The end of a capped receipt list, on the real read. A server with another
// page offers it; a list cut short with no next page says it is not everything.

type HandledForYou = components["schemas"]["HandledForYou"];

const page: HandledForYou = {
  as_of: "2026-09-05T09:00:00Z",
  truncated: false,
  receipts: [
    {
      id: "00000000-0000-4000-8000-0000000000e1",
      kind: "email_sent",
      summary: "Sent the confirmation to Kirsten",
      occurred_at: "2026-09-05T08:12:00Z",
    },
  ],
};

function ListEnd() {
  return <ReceiptsMore handled={useHandledForYou()} />;
}

function endStory(answer: HandledForYou): Story["render"] {
  return () => {
    installFetchStub({ "GET /worklist/handled": () => jsonResponse(answer) });
    return (
      <StoryProviders>
        <ListEnd />
      </StoryProviders>
    );
  };
}

const meta: Meta = { title: "Records/Worklist/Receipts list end" };
export default meta;
type Story = StoryObj;

export const MorePages: Story = {
  render: endStory({ ...page, next_cursor: "cursor-2" }),
};

export const CutShort: Story = {
  render: endStory({ ...page, truncated: true }),
};

export const CutShortDark: Story = {
  ...CutShort,
  globals: { theme: "dark" },
};
