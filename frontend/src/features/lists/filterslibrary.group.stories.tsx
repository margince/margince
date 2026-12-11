// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import type { SavedView } from "../../lib/savedviews.queries";
import {
  listsMe,
  liveList,
  READER_ID,
  shortlist,
  TEAM_ID,
  teamsPage,
} from "../../testing/lists.fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { LibraryGroupPanel } from "./filterslibrary.group";
import type { LibraryReads } from "./filterslibrary.reads";
import { type CutShortRead, type LibraryItem, libraryItems } from "./library";

// One group of the library: its rows run edge to edge in the panel. What its
// reads have not answered yet stands in a padded band of its own.
const meta: Meta = {
  title: "Patterns/Filters and views/Library group",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const BERLIN: SavedView = {
  id: "v1",
  owner_id: READER_ID,
  resource: "contacts",
  name: "Berlin contacts",
  query: { filter: { and: [{ field: "city", op: "eq", value: "Berlin" }] } },
  version: 1,
};

const ROWS = libraryItems(
  [
    BERLIN,
    {
      ...BERLIN,
      id: "v-name",
      name: "By name",
      query: { list: { sort: "full_name" } },
    },
  ],
  [
    {
      ...shortlist,
      id: "L-dinner",
      name: "Dinner guests",
      owner_id: READER_ID,
    },
  ],
);

const ANSWERED: LibraryReads = {
  items: ROWS,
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

const captionOf = (item: LibraryItem) => {
  switch (item.kind) {
    case "list":
      return item.list.purpose ?? "";
    case "listView":
      return "Saved on the Contacts list";
    case "view":
      return "City is Berlin";
  }
};

function group(
  rows: readonly LibraryItem[],
  reads: LibraryReads,
  which: "mine" | "shared" = "mine",
  cutShort: readonly CutShortRead[] = [],
) {
  installFetchStub({
    "GET /me": listsMe(true, [TEAM_ID]),
    "GET /teams": () => jsonResponse(teamsPage),
  });
  return (
    <StoryProviders>
      <div className="page-pane">
        <LibraryGroupPanel
          group={which}
          rows={rows}
          reads={reads}
          narrowed={false}
          captionOf={captionOf}
          cutShort={cutShort}
          returnFocusTo={() => null}
        />
      </div>
    </StoryProviders>
  );
}

export const Rows: Story = {
  render: () => group(ROWS, ANSWERED),
};

export const RowsDark: Story = {
  ...Rows,
  globals: { theme: "dark" },
};

// The table folds by its own width: kind and audience move under the name.
export const RowsPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => group(ROWS, ANSWERED),
};

// Both reads stopped at their cap in the one group drawn. The count is a
// floor, and the foot names each read and where it stopped.
export const Truncated: Story = {
  render: () =>
    group(
      ROWS,
      {
        ...ANSWERED,
        truncated: true,
        viewsTruncated: true,
        listsTruncated: true,
        viewsLimit: 200,
        listsLimit: 200,
        countable: false,
      },
      "mine",
      ["views", "lists"],
    ),
};

// A name and a caption too long for the row are cut, never wrapped.
export const LongContent: Story = {
  render: () =>
    group(
      libraryItems(
        [
          {
            ...BERLIN,
            name: "Contacts in Berlin and Brandenburg who came to the spring partner day",
          },
        ],
        [
          {
            ...liveList,
            id: "L-long",
            owner_id: READER_ID,
            name: "Renewal watch for every account management region in the DACH market",
            purpose:
              "Contracts up for renewal before March, owned by account management and reviewed each week",
          },
        ],
      ),
      ANSWERED,
    ),
};

export const Loading: Story = {
  render: () =>
    group([], {
      ...ANSWERED,
      settled: false,
      viewsPending: true,
      listsPending: true,
      readOf: () => "pending",
    }),
};

// Nothing shared yet: the line keeps the panel's padding.
export const Empty: Story = {
  render: () => group([], ANSWERED, "shared"),
};

export const LiveListRow: Story = {
  render: () => group(libraryItems([], [liveList]), ANSWERED, "shared"),
};
