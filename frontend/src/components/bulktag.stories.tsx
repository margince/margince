// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { OverflowMenu } from "../design-system/atoms";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TagVerbs } from "./bulktag";
import { CreateTagWay, TagListFooter } from "./tagwayforward";

// "Add tag" and "Remove tag" under the bulk bar's More: each opens a tag
// picker, and a pick opens the change's preview.
const meta: Meta = {
  title: "Records/Bulk change/Tag",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function Verbs() {
  installFetchStub({
    "GET /me": meRoute({}),
    "GET /tags": () =>
      jsonResponse({
        data: [
          { id: "t-key", name: "Key account", version: 1 },
          { id: "t-launch", name: "Launch reference", version: 1 },
        ],
        page: { has_more: false },
      }),
  });
  return (
    <StoryProviders>
      <OverflowMenu label="More" text="More" face="button" glyphs="action">
        <TagVerbs onPick={() => {}} />
      </OverflowMenu>
    </StoryProviders>
  );
}

export const InMoreMenu: Story = { render: () => <Verbs /> };

/** A typed word with no match, for a seat that may create it. The list was cut,
 *  so the foot says that too. */
export const CreateTheTypedWord: Story = {
  render: () => (
    <StoryProviders>
      <div className="form-stack" style={{ maxInlineSize: "20rem" }}>
        <CreateTagWay
          term="Trade fair 2027"
          disabled={false}
          onCreate={() => {}}
        />
        <TagListFooter canCreate truncated />
      </div>
    </StoryProviders>
  ),
};
