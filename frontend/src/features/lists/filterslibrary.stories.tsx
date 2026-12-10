// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { FilterVocabulary } from "../../lib/filterdata";
import type { List } from "../../lib/lists.queries";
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
import { FiltersScreen } from "./filters";

// `#/filters`: every saved view and list the reader can use, in one library.
const meta: Meta<typeof FiltersScreen> = {
  title: "Patterns/Filters and views/Library",
  component: FiltersScreen,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof FiltersScreen>;

const view = (
  id: string,
  name: string,
  resource: SavedView["resource"],
  filter: unknown,
): SavedView => ({
  id,
  owner_id: READER_ID,
  resource,
  name,
  query: { filter },
  version: 1,
});

const VIEWS: SavedView[] = [
  view("v1", "Berlin contacts", "contacts", {
    and: [{ field: "city", op: "eq", value: "Berlin" }],
  }),
  view("v2", "Fleet companies", "companies", {
    and: [{ field: "industry", op: "eq", value: "automotive" }],
  }),
  view("v3", "Deals in the last two stages", "deals", {
    and: [{ field: "stage_id", op: "in", value: ["s-4", "s-5"] }],
  }),
];

const OWN_LISTS: List[] = [
  {
    ...shortlist,
    id: "L-dinner",
    name: "Dinner guests",
    sharing: "private",
    owner_id: READER_ID,
    purpose: "Invited to the October dinner",
    health: "ok",
  },
  {
    ...shortlist,
    id: "L-renewals",
    name: "Renewal watch",
    sharing: "private",
    owner_id: READER_ID,
    steward_id: OTHER_OWNER_ID,
    purpose: "Contracts up for renewal before March",
    health: "ok",
  },
  {
    ...liveList,
    id: "L-hot",
    name: "Hot leads this quarter",
    entity_type: "lead",
    sharing: "private",
    purpose: "",
    visible_count: 18,
    since_last_visit: undefined,
    definition: { and: [{ field: "classification", op: "eq", value: "hot" }] },
  },
  { ...liveList, id: "L-de", name: "German accounts", team_id: TEAM_ID },
  liveList,
];

const LISTS: List[] = [
  ...OWN_LISTS,
  {
    ...liveList,
    id: "L-partners",
    name: "Partner referrals",
    owner_id: OTHER_OWNER_ID,
    purpose: "Companies our partners sent us this year",
    since_last_visit: undefined,
  },
  {
    ...shortlist,
    id: "L-board",
    name: "Board introductions",
    sharing: "private",
    owner_id: OTHER_OWNER_ID,
    steward_id: READER_ID,
    health: "ok",
  },
  shortlist,
];

const ARCHIVED: List = {
  ...shortlist,
  id: "L-spring",
  name: "Spring launch invitees",
  sharing: "team",
  health: "ok",
  archived_at: "2026-06-01T00:00:00Z",
};

/** A row at every column's edge: a health badge beside a long name, a
 * five-figure count with its pulse, and a long team name. */
const HARD_LIST: List = {
  ...liveList,
  id: "L-hard",
  name: "Q1 enterprise renewals shared with the whole strategic accounts team for weekly review",
  purpose: "",
  sharing: "team",
  team_id: TEAM_ID,
  owner_id: OTHER_OWNER_ID,
  health: "invalid",
  visible_count: 12345,
  since_last_visit: { since: "2026-09-28T17:00:00Z", entered: 12, left: 3 },
};

const LONG_TEAM_NAME =
  "DACH Enterprise Strategic Accounts and Partner Channel Sales";

const VOCABULARY: FilterVocabulary = {
  resource: "contact",
  fields: [
    { name: "city", type: "text", operators: ["eq"], custom: false },
    { name: "industry", type: "text", operators: ["eq"], custom: false },
    {
      name: "stage_id",
      type: "id",
      operators: ["in"],
      custom: false,
      references: "stage",
    },
    {
      name: "classification",
      type: "picklist",
      operators: ["eq"],
      custom: false,
      options: ["hot", "warm", "cold"],
    },
  ],
};

const FAILED = () => jsonResponse({ title: "Server error", status: 500 }, 500);

/** Each story names its own address, since the catalog keeps one window. */
function routes(
  options: Readonly<{
    hash?: string;
    listsOn?: boolean;
    views?: readonly SavedView[];
    lists?: readonly List[];
    listsFail?: boolean;
    viewsFail?: boolean;
    /** Neither catalog read ever answers. */
    readsPending?: boolean;
    truncated?: boolean;
    /** Every `GET /lists` after the first, the capped one, never answers. */
    searchPending?: boolean;
    mePending?: boolean;
    teamName?: string;
  }> = {},
) {
  globalThis.location.hash = options.hash ?? "#/filters";
  let listReads = 0;
  const page = (data: readonly unknown[]) =>
    options.readsPending
      ? new Promise<Response>(() => {})
      : jsonResponse({ data, page: { has_more: options.truncated === true } });
  installFetchStub({
    "GET /me": options.mePending
      ? () => new Promise<Response>(() => {})
      : listsMe(options.listsOn ?? true, [TEAM_ID]),
    "GET /teams": () =>
      jsonResponse({
        ...teamsPage,
        data: teamsPage.data.map((team) => ({
          ...team,
          name: options.teamName ?? team.name,
        })),
      }),
    "GET /views": () =>
      options.viewsFail ? FAILED() : page(options.views ?? VIEWS),
    "GET /lists": () => {
      listReads += 1;
      if (options.searchPending && listReads > 1) {
        return new Promise<Response>(() => {});
      }
      return options.listsFail ? FAILED() : page(options.lists ?? LISTS);
    },
    "GET /filters/vocabulary": () => jsonResponse(VOCABULARY),
  });
}

// Both groups: the reader's own lists, team ones too, and lists someone else or
// nobody owns.
export const Populated: Story = {
  render: () => {
    routes();
    return <FiltersScreen />;
  },
};

export const PopulatedDark: Story = {
  ...Populated,
  globals: { theme: "dark" },
};

// The reader owns every list: their own group holds them all, and the shared
// one says no one has shared a list with them.
export const NothingSharedWithMe: Story = {
  render: () => {
    routes({ lists: OWN_LISTS });
    return <FiltersScreen />;
  },
};

// Nothing saved yet: one note naming the three kinds, the record types that
// start a first filter, and no search or pills to narrow nothing.
export const FirstRun: Story = {
  render: () => {
    routes({ views: [], lists: [] });
    return <FiltersScreen />;
  },
};

// Lists switched off: one panel of saved views, no kind, no Shortlist verb.
export const ListsOffWithViews: Story = {
  render: () => {
    routes({ listsOn: false });
    return <FiltersScreen />;
  },
};

export const ListsOffEmpty: Story = {
  render: () => {
    routes({ listsOn: false, views: [] });
    return <FiltersScreen />;
  },
};

// The Companies pill pressed: the verb names the record type it will start.
export const CutToCompanies: Story = {
  render: () => {
    routes({ hash: "#/filters?type=companies" });
    return <FiltersScreen />;
  },
};

// The reads are out: the toolbar is up, each group holds its place.
export const Loading: Story = {
  render: () => {
    routes({ readsPending: true });
    return <FiltersScreen />;
  },
};

export const LoadingDark: Story = {
  ...Loading,
  globals: { theme: "dark" },
};

// Each no-hits line offers the one verb that undoes what hid the rows.
export const NoHits: Story = {
  render: () => {
    routes({ hash: "#/filters?q=zzz" });
    return <FiltersScreen />;
  },
};

export const NoTypeHits: Story = {
  render: () => {
    routes({
      hash: "#/filters?type=leads",
      lists: LISTS.filter((list) => list.entity_type !== "lead"),
    });
    return <FiltersScreen />;
  },
};

export const NoHitsUnderAType: Story = {
  render: () => {
    routes({ hash: "#/filters?q=zzz&type=deals" });
    return <FiltersScreen />;
  },
};

// The lists did not load: one notice stands above the groups. The reader's own
// group keeps its saved views; the shared one would hold only the failure.
export const PartialFailureListsDown: Story = {
  render: () => {
    routes({ listsFail: true });
    return <FiltersScreen />;
  },
};

export const PartialFailureViewsDown: Story = {
  render: () => {
    routes({ viewsFail: true });
    return <FiltersScreen />;
  },
};

// Both reads failed: one notice whose Retry asks both again, and no group. The
// server sent only its status phrase, so the cause is the catalog's own line.
export const BothReadsDown: Story = {
  render: () => {
    routes({ listsFail: true, viewsFail: true });
    return <FiltersScreen />;
  },
};

export const BothReadsDownDark: Story = {
  ...BothReadsDown,
  globals: { theme: "dark" },
};

// Both reads stopped at the server's cap: the pills drop their counts and the
// group counts read as floors. Each read's note names it, once, in its group.
export const Truncated: Story = {
  render: () => {
    routes({ truncated: true });
    return <FiltersScreen />;
  },
};

// A search past the cap waits for the server before it says nothing matched.
export const SearchingPastTheCap: Story = {
  render: () => {
    routes({ hash: "#/filters?q=zzz", truncated: true, searchPending: true });
    return <FiltersScreen />;
  },
};

export const ArchivedShown: Story = {
  render: () => {
    routes({ hash: "#/filters?archived=1", lists: [...LISTS, ARCHIVED] });
    return <FiltersScreen />;
  },
};

// Archived lists asked for when there are none: the toggle says so beside it,
// on one line, and the toolbar keeps its height.
export const ArchivedNone: Story = {
  render: () => {
    routes({ hash: "#/filters?archived=1" });
    return <FiltersScreen />;
  },
};

// That row on a tablet. The name keeps its floor beside the health badge, the
// count and its pulse show whole, and the team name is cut.
export const HardData: Story = {
  globals: { viewport: { value: "tablet" } },
  render: () => {
    routes({ lists: [...LISTS, HARD_LIST], teamName: LONG_TEAM_NAME });
    return <FiltersScreen />;
  },
};

export const HardDataWide: Story = {
  render: HardData.render,
};

// Names and captions longer than the row are cut at every width.
export const LongContent: Story = {
  render: () => {
    routes({
      views: [
        view(
          "v-long",
          "Contacts in Berlin and Brandenburg who came to the spring partner day",
          "contacts",
          { and: [{ field: "city", op: "eq", value: "Berlin" }] },
        ),
      ],
      lists: [
        {
          ...liveList,
          id: "L-long",
          name: "Renewal watch for every account management region in the DACH market",
          purpose:
            "Contracts up for renewal before March, owned by account management and reviewed each week",
          team_id: TEAM_ID,
        },
      ],
    });
    return <FiltersScreen />;
  },
};

export const LongContentPhone: Story = {
  ...LongContent,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const RowMenuOpen: Story = {
  render: () => {
    routes();
    return <FiltersScreen />;
  },
  play: async ({ canvasElement }) => {
    // state: the row menu opens only on a press of its trigger.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "More actions for Berlin contacts",
      }),
    );
    await canvas.findByRole("button", {
      name: "More actions for Berlin contacts",
      expanded: true,
    });
  },
};

export const TypePickerOpen: Story = {
  render: () => {
    routes();
    return <FiltersScreen />;
  },
  play: async ({ canvasElement }) => {
    // state: the type picker opens only on a press of New filter.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "New filter" }),
    );
    await canvas.findByRole("button", { name: "New filter", expanded: true });
  },
};

export const TypePickerOpenDark: Story = {
  ...TypePickerOpen,
  globals: { theme: "dark" },
};

// At 390px New filter leads, New Shortlist is one press behind More, and each
// row folds its facts under its name.
export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => {
    routes();
    return <FiltersScreen />;
  },
};

export const PhoneDark: Story = {
  ...Phone,
  globals: { viewport: { value: "phone" }, theme: "dark" },
};

export const FirstRunPhone: Story = {
  ...FirstRun,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The session has not answered: one pending body, and neither layout.
export const MePending: Story = {
  render: () => {
    routes({ mePending: true });
    return <FiltersScreen />;
  },
};
