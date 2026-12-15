// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { createRef } from "react";
import { fn } from "storybook/test";
import {
  listsMe,
  liveList,
  shortlist,
  TEAM_ID,
} from "../../testing/lists.fixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import type { LibraryReads } from "./filterslibrary.reads";
import { LibraryToolbar } from "./filterslibrary.toolbar";
import { type LibraryCut, type LibraryItem, libraryItems } from "./library";

const meta: Meta = {
  title: "Patterns/Filters and views/Library toolbar",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const ITEMS = libraryItems([], [liveList, shortlist]);

const ANSWERED: LibraryReads = {
  items: ITEMS,
  settled: true,
  failed: false,
  viewsPending: false,
  viewsFailed: false,
  viewsError: null,
  listsPending: false,
  listsFailed: false,
  listsError: null,
  listsHeld: false,
  searchPending: false,
  readOf: () => "answered",
  truncated: false,
  viewsTruncated: false,
  listsTruncated: false,
  countable: true,
  viewsLimit: 0,
  listsLimit: 0,
  retryViews: fn(),
  retryLists: fn(),
};

const UNCUT: LibraryCut = { q: "", type: "all", archived: false };

function toolbar(cut: LibraryCut, reads: LibraryReads = ANSWERED) {
  installFetchStub({ "GET /me": listsMe(true, [TEAM_ID]) });
  const captionOf = (item: LibraryItem) =>
    item.kind === "list" ? (item.list.purpose ?? "") : "";
  return (
    <StoryProviders>
      <div className="wrap library-page">
        <LibraryToolbar
          cut={cut}
          reads={reads}
          shown={reads.items}
          captionOf={captionOf}
          finders
          listsOn
          searchRef={createRef()}
          archivedRef={createRef()}
        />
      </div>
    </StoryProviders>
  );
}

export const Uncut: Story = {
  render: () => toolbar(UNCUT),
};

// The lists read still out: the archived toggle already holds its place.
export const ListsPending: Story = {
  render: () =>
    toolbar(UNCUT, { ...ANSWERED, listsPending: true, countable: false }),
};

// A search the pills count under: a pill that would show nothing says 0.
export const Searched: Story = {
  render: () => toolbar({ ...UNCUT, q: "quiet" }),
};

// Archived lists asked for when there are none, said on the toggle's line.
export const ArchivedNone: Story = {
  render: () => toolbar({ ...UNCUT, archived: true }),
};

export const ArchivedNonePhone: Story = {
  ...ArchivedNone,
  globals: { viewport: { value: "phone" } },
};

export const ArchivedNoneDark: Story = {
  ...ArchivedNone,
  globals: { theme: "dark" },
};
