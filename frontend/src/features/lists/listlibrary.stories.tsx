// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { Panel } from "../../design-system/panel";
import { en as englishCopy } from "../../i18n/en";
import type { SavedView } from "../../lib/savedviews.queries";
import {
  listsMe,
  liveList,
  OTHER_OWNER_ID,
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
import { type LibraryItem, libraryItems } from "./library";
import { LibraryTable, NewShortlistAction } from "./listlibrary";

// The one table every library group draws: a saved view and a list read alike,
// the name a link stretched over its row, and only a list counted. A kind is
// neutral except a Live List's, which wears info's tint and the live dot. Both
// list groups say who can find each list; a phone folds the facts under the name.
const meta: Meta = { title: "Patterns/Filters and views/Library table" };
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

const mine = libraryItems(
  [BERLIN],
  [
    {
      ...shortlist,
      id: "L-dinner",
      name: "Dinner guests",
      sharing: "private",
      owner_id: READER_ID,
    },
    {
      ...shortlist,
      id: "L-renewals",
      name: "Renewal watch",
      sharing: "private",
      owner_id: READER_ID,
      steward_id: OTHER_OWNER_ID,
      health: "ok",
    },
    { ...liveList, id: "L-de", name: "German accounts", team_id: TEAM_ID },
    liveList,
  ],
);
const shared = libraryItems(
  [],
  [
    { ...liveList, id: "L-theirs", name: "Theirs", owner_id: OTHER_OWNER_ID },
    {
      ...shortlist,
      id: "L-board",
      name: "Board introductions",
      sharing: "private",
      owner_id: OTHER_OWNER_ID,
      steward_id: READER_ID,
    },
    shortlist,
  ],
);

/** The caption a row carries: a list's purpose, a view's filter as words. */
const captionOf = (item: LibraryItem) => {
  switch (item.kind) {
    case "list":
      return item.list.purpose ?? "";
    case "listView":
      return englishCopy[`filters.library.savedOn.${item.type}`];
    case "view":
      return "City is Berlin";
  }
};

/** Views saved on the Contacts and Projects lists, beside one built here. */
const savedOnLists = libraryItems(
  [
    BERLIN,
    {
      ...BERLIN,
      id: "v-name",
      name: "By name",
      query: { list: { sort: "full_name" } },
    },
    {
      ...BERLIN,
      id: "v-stalled",
      resource: "projects",
      name: "Stalled builds",
      query: { list: { filters: { status: "on_hold" } } },
    },
  ],
  [],
);

function table(
  items: readonly LibraryItem[],
  group: "mine" | "shared",
  folded = false,
) {
  installFetchStub({
    "GET /me": listsMe(true, [TEAM_ID]),
    "GET /teams": () => jsonResponse(teamsPage),
  });
  return (
    <StoryProviders>
      <Panel title="Library">
        <LibraryTable
          label="Library"
          items={items}
          group={group}
          captionOf={captionOf}
          folded={folded}
        />
      </Panel>
    </StoryProviders>
  );
}

export const MineRowsWithWho: Story = {
  render: () => table(mine, "mine"),
};

// A view saved on a list says which list, and opens there; its ⋯ still
// renames and deletes it.
export const ViewsSavedOnLists: Story = {
  render: () => table(savedOnLists, "mine"),
};

export const ViewsSavedOnListsDark: Story = {
  globals: { theme: "dark" },
  render: () => table(savedOnLists, "mine"),
};

export const SharedRowsWithWho: Story = {
  render: () => table(shared, "shared"),
};

// The Live List badge's tint and dot are colour-mixed from the theme's tokens,
// so they are checked in the dark theme too.
export const SharedRowsDark: Story = {
  globals: { theme: "dark" },
  render: () => table(shared, "shared"),
};

// Folded, the kind, the count and who can find it move under the name, and
// ⋯ stays at the row's end.
export const FoldedAtPhoneWidth: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => table(shared, "shared", true),
};

export const MineFoldedAtPhoneWidth: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => table(mine, "mine", true),
};

export const ArchivedRow: Story = {
  render: () =>
    table(
      libraryItems(
        [],
        [
          {
            ...shortlist,
            name: "Spring launch invitees",
            health: "ok",
            archived_at: "2026-06-01T00:00:00Z",
          },
        ],
      ),
      "shared",
    ),
};

// A Live List whose filter no longer works has no count: it says its type,
// and keeps what it gained and lost since the last visit.
export const UncountedLiveList: Story = {
  render: () =>
    table(
      libraryItems(
        [],
        [{ ...liveList, health: "invalid", visible_count: null }],
      ),
      "shared",
    ),
};

/** New Shortlist pressed: its name, what it is for, its record type and audience. */
export const StartingAShortlist: Story = {
  render: () => {
    installFetchStub({
      "GET /me": listsMe(true, [TEAM_ID]),
      "GET /teams": () => jsonResponse(teamsPage),
    });
    return (
      <StoryProviders>
        <NewShortlistAction />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the dialog opens only on a press of New Shortlist.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["lists.newShortlist"],
      }),
    );
    await within(document.body).findByRole("dialog");
  },
};
