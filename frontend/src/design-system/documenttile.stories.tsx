// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Badge } from "./atoms";
import { DocumentTile } from "./documenttile";

// A document as a tile: the kind on the stage, a mark in its far corner, and
// the title as the door. A stored file previews; a dialog door opens over the
// page; a lapsed file recedes.

const meta: Meta<typeof DocumentTile> = {
  title: "Components/Text and data display/Document tile",
  component: DocumentTile,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div style={{ maxWidth: "16rem" }}>
        <Story />
      </div>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof DocumentTile>;

export const StoredFile: Story = {
  args: {
    filename: "Retrofit-proposal-v2.pdf",
    title: "Retrofit-proposal-v2.pdf",
    anchor: {
      href: "/v1/attachments/a-1",
      download: "Retrofit-proposal-v2.pdf",
    },
    mark: <Badge>Current</Badge>,
    meta: ["Proposal/Offer", "6 Nov 2026"],
  },
};

// A door that opens a dialog over the page, as the Deal Room's reader does.
export const OpensDialog: Story = {
  args: {
    filename: "MSA-draft.docx",
    title: "Master agreement, draft",
    open: () => undefined,
    meta: ["Shared", "84 KB"],
  },
};

// A web address: the link leaves for its own tab and never previews here.
export const WebLink: Story = {
  args: {
    filename: "Pricing page",
    title: "Pricing page",
    anchor: {
      href: "https://example.com/pricing",
      target: "_blank",
      rel: "noopener noreferrer",
    },
    meta: ["Links sent", "6 Nov 2026"],
  },
};

// A link to a Google file: no extension to read, so the caller names the kind.
export const GoogleFile: Story = {
  args: {
    filename: "docs.google.com",
    kind: "Sheets",
    title: "Rollout budget 2027",
    anchor: {
      href: "https://docs.google.com/spreadsheets/d/abc/edit",
      target: "_blank",
      rel: "noopener noreferrer",
    },
    meta: ["docs.google.com", "Offer", "19 Nov 2026"],
  },
};

export const Superseded: Story = {
  args: {
    ...StoredFile.args,
    lapsed: true,
    mark: <Badge tone="warning">Superseded</Badge>,
  },
};

export const Row: Story = {
  decorators: [
    (Story) => (
      <div style={{ width: "36rem" }}>
        <Story />
      </div>
    ),
  ],
  args: {
    filename: "Retrofit-proposal-v2.pdf",
    title: "Retrofit proposal",
    anchor: {
      href: "/v1/attachments/a-1",
      download: "Retrofit-proposal-v2.pdf",
    },
    layout: "row",
    mark: <Badge>Current</Badge>,
    meta: ["Offer", "12 Oct"],
  },
};

// A stored picture shows itself on the stage, as a photo kept from a chat does.
export const Picture: Story = {
  args: {
    filename: "Photo 2026-12-11 08-45-30.jpg",
    title: "Photo 2026-12-11 08-45-30.jpg",
    anchor: {
      href: "/v1/attachments/photo.png",
      download: "Photo 2026-12-11 08-45-30.jpg",
    },
    picture: "/v1/attachments/photo.png",
    meta: ["Message attachment", "11 Dec 2026"],
  },
};

// A picture in a list row: the badge ends the row and no stamp covers the
// picture, in either theme.
export const PictureRow: Story = {
  decorators: Row.decorators,
  args: {
    ...Picture.args,
    layout: "row",
    mark: <Badge job="status">Current</Badge>,
  },
  play: async ({ canvasElement }) => {
    // browser: layout, nothing on the row is drawn over its picture
    const picture = canvasElement.querySelector(".board-doc-picture");
    if (!(picture instanceof HTMLElement)) throw new Error("Picture missing");
    const box = picture.getBoundingClientRect();
    for (const part of canvasElement.querySelectorAll(
      ".board-doc-kind, .board-doc-mark",
    )) {
      const over = part.getBoundingClientRect();
      const visible = over.width > 0 && over.height > 0;
      const overlaps =
        over.left < box.right &&
        over.right > box.left &&
        over.top < box.bottom &&
        over.bottom > box.top;
      if (visible && overlaps)
        throw new Error(`${part.className} covers the picture`);
    }
  },
};
