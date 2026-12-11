// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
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

// One file of each kind a chat sends: a photo is drawn, a voice note plays, and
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
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getAllByRole("img")).toHaveLength(1);
    await expect(canvas.getByRole("img", { name: "photo.jpg" })).toBeTruthy();
    await expect(canvasElement.querySelector("audio")).not.toBeNull();
    await expect(canvas.getByText("logo.svg")).toBeTruthy();
    await expect(canvas.getByText("bao-gia-thang-12.pdf")).toBeTruthy();
  },
};
