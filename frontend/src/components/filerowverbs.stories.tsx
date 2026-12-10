// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { en } from "../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { FileVerbs } from "./filerowverbs";

// A document row's menu: Edit and Delete for an upload, after the page's own
// verbs, each row led by its glyph.
const meta: Meta = { title: "Patterns/File row verbs" };
export default meta;
type Story = StoryObj;

type Attachment = components["schemas"]["Attachment"];

const UPLOAD: Attachment = {
  id: "f-1",
  filename: "order_form.pdf",
  category: "other",
  doc_state: "current",
  pinned: false,
  created_at: "2026-08-17T09:00:00Z",
  entity_type: "deal",
  entity_id: "deal-1",
  source: "upload",
  captured_by: "human:u-1",
};

export const AnUploadWithThePagesVerb: Story = {
  render: () => {
    installFetchStub({ "GET /me": meRoute({ deal: ["read", "update"] }) });
    return (
      <StoryProviders>
        <FileVerbs
          file={UPLOAD}
          extra={<Button action="hide">{en["files.hide"]}</Button>}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: /order_form/,
      }),
    );
    const remove = await screen.findByRole("button", {
      name: en["files.delete"],
    });
    await expect(
      remove
        .querySelector(":scope > .action-glyph")
        ?.getAttribute("data-action"),
    ).toBe("delete");
  },
};
