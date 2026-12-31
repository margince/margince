// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { StoryProviders } from "../testing/story-utils";
import {
  type ImapSendDraft,
  ImapSendFields,
  READ_ONLY,
} from "./imap-send-fields";

// The part of the mailbox form that asks how a mailbox sends.
const meta: Meta<typeof ImapSendFields> = {
  title: "Settings/You/Connections/IMAP send fields",
  component: ImapSendFields,
};
export default meta;
type Story = StoryObj<typeof ImapSendFields>;

function Fields({ start }: Readonly<{ start: ImapSendDraft }>) {
  const [draft, setDraft] = useState(start);
  return (
    <StoryProviders>
      <ImapSendFields
        draft={draft}
        onChange={setDraft}
        imapHost="mail.example.org"
      />
    </StoryProviders>
  );
}

export const ReadingOnly: Story = {
  render: () => <Fields start={READ_ONLY} />,
};

export const Sending: Story = {
  render: () => <Fields start={{ ...READ_ONLY, on: true }} />,
};
