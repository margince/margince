// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { MessageFiles } from "./messagefiles";

const meta = {
  title: "Components/Text and data display/Message files",
  component: MessageFiles,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof MessageFiles>;

export default meta;
type Story = StoryObj<typeof meta>;

// One file of each kind a chat sends. A photo is drawn and a voice note plays;
// a document or a vector image is a chip.
export const EachKind: Story = {
  args: {
    files: [
      {
        id: "photo.png",
        filename: "photo.jpg",
        content_type: "image/jpeg",
        byte_size: 48_211,
      },
      {
        id: "chat-voice",
        filename: "voice.aac",
        content_type: "audio/aac",
        byte_size: 19_712,
      },
      {
        id: "chat-offer",
        filename: "bao-gia-thang-12.pdf",
        content_type: "application/pdf",
        byte_size: 4_281_034,
      },
      {
        id: "chat-logo",
        filename: "logo.svg",
        content_type: "image/svg+xml",
        byte_size: 2_048,
      },
    ],
  },
};

// A file kept by name only is a quieter chip with no link, its sentence saying
// why. A photo whose bytes are gone falls back to the chip it would otherwise be.
export const WithheldAndMissing: Story = {
  args: {
    files: [
      {
        id: "chat-private",
        filename: "Photo 2026-12-11 08-45-30.jpg",
        content_type: "image/jpeg",
        bytes_withheld: true,
        withheld_reason: "private",
      },
      {
        id: "chat-not-addressed",
        filename: "hop-dong.pdf",
        content_type: "application/pdf",
        bytes_withheld: true,
        withheld_reason: "not_addressed",
      },
      {
        id: "chat-photo-gone",
        filename: "Photo 2026-12-11 08-46-02.jpg",
        content_type: "image/jpeg",
        byte_size: 51_002,
      },
    ],
  },
};
