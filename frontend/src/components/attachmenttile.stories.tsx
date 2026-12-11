// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../api/schema";
import { StoryProviders } from "../testing/story-utils";
import { AttachmentGrid, AttachmentTile } from "./attachmenttile";

type Attachment = components["schemas"]["Attachment"];

const meta = {
  title: "Components/Text and data display/Attachment tile",
  component: AttachmentTile,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
} satisfies Meta<typeof AttachmentTile>;

export default meta;
type Story = StoryObj<typeof meta>;

function chatFile(overrides: Partial<Attachment>): Attachment {
  return {
    id: "photo.png",
    entity_type: "contact",
    entity_id: "c-1",
    filename: "Photo 2026-12-11 08-45.jpg",
    category: "message_attachment",
    content_type: "image/jpeg",
    source: "zalo_oa",
    captured_by: "connector:zalo_oa:a-1",
    created_at: "2026-12-11T01:45:00Z",
    ...overrides,
  };
}

// The files a chat left on a record. A photo with its bytes shows itself, while
// one kept by name only, or of any other kind, draws a page.
export const ChatFiles: Story = {
  args: { file: chatFile({}) },
  render: () => (
    <AttachmentGrid>
      <li>
        <AttachmentTile file={chatFile({})} />
      </li>
      <li>
        <AttachmentTile
          file={chatFile({
            id: "kept-by-name",
            filename: "Photo 2026-12-10 17-02.jpg",
            bytes_withheld: true,
          })}
        />
      </li>
      <li>
        <AttachmentTile
          file={chatFile({
            id: "chat-offer",
            filename: "bao-gia-thang-12.pdf",
            content_type: "application/pdf",
          })}
        />
      </li>
    </AttachmentGrid>
  ),
  play: async ({ canvasElement }) => {
    const pictures = canvasElement.querySelectorAll(".board-doc-picture");
    await expect(pictures).toHaveLength(1);
    await expect(pictures[0]?.getAttribute("src")).toBe(
      "/v1/attachments/photo.png",
    );
    await expect(
      canvasElement.querySelectorAll(".board-doc-page"),
    ).toHaveLength(2);
    await expect(
      within(canvasElement).getAllByText("Message attachment", {
        exact: false,
      }),
    ).toHaveLength(3);
  },
};
