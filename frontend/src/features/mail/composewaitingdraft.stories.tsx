// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { WaitingDraftNotice } from "./composewaitingdraft";

// The draft waiting on a record, as the band says it on the record's other
// tabs. The Overview's Focus card holds it as a step instead.

type MailDraft = components["schemas"]["MailDraft"];

const meta = {
  title: "Patterns/Compose mail/Draft waiting",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

const draft: MailDraft = {
  id: "d-1",
  anchor_type: "contact",
  anchor_id: "p-1",
  to: ["dana@brandt.example"],
  cc: [],
  bcc: [],
  subject: "Retrofit timeline",
  body: "Dana, the walkthrough moves to Thursday.",
  version: 1,
  agent_drafted: false,
  created_at: "2026-08-12T09:00:00Z",
  updated_at: "2026-08-12T09:00:00Z",
};

export const SavedByTheReader: Story = {
  render: () => (
    <StoryProviders>
      <WaitingDraftNotice draft={draft} onOpen={() => undefined} />
    </StoryProviders>
  ),
};

export const LeftByAnAgent: Story = {
  render: () => (
    <StoryProviders>
      <WaitingDraftNotice
        draft={{ ...draft, agent_drafted: true }}
        onOpen={() => undefined}
      />
    </StoryProviders>
  ),
};
