// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { fn } from "storybook/test";
import { ProblemError } from "../../lib/problem";
import { listsMe, TEAM_ID } from "../../testing/lists.fixtures";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import type { LibraryReads } from "./filterslibrary.reads";
import { FirstRun, NoHits, ReadsFailed } from "./filterslibrary.states";

const meta: Meta = {
  title: "Patterns/Filters and views/Library states",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function page(node: ReactNode) {
  installFetchStub({ "GET /me": listsMe(true, [TEAM_ID]) });
  return (
    <StoryProviders>
      <div className="wrap library-page page-pane">{node}</div>
    </StoryProviders>
  );
}

/** What the server answers for an opaque failure: its status phrase alone. */
const OPAQUE = new ProblemError({
  title: "Internal Server Error",
  status: 500,
  code: "internal",
});

const FAILED: LibraryReads = {
  items: [],
  settled: true,
  failed: true,
  viewsPending: false,
  viewsFailed: true,
  viewsError: OPAQUE,
  listsPending: false,
  listsFailed: true,
  listsError: OPAQUE,
  listsHeld: false,
  searchPending: false,
  readOf: () => "failed",
  truncated: false,
  viewsTruncated: false,
  listsTruncated: false,
  countable: false,
  viewsLimit: 0,
  listsLimit: 0,
  retryViews: fn(),
  retryLists: fn(),
};

// Both reads failed: one notice, one Retry, and the catalog's own cause.
export const BothFailed: Story = {
  render: () => page(<ReadsFailed reads={FAILED} />),
};

export const BothFailedDark: Story = {
  ...BothFailed,
  globals: { theme: "dark" },
};

// One read failed, with words the server wrote for a reader.
export const ListsFailedWithCause: Story = {
  render: () =>
    page(
      <ReadsFailed
        reads={{
          ...FAILED,
          viewsFailed: false,
          listsError: new ProblemError({
            title: "Service Unavailable",
            status: 503,
            detail: "Lists are being moved. They are back in a minute.",
          }),
        }}
      />,
    ),
};

export const FirstRunWithLists: Story = {
  render: () =>
    page(<FirstRun listsOn archivedAsked={false} onShowArchived={fn()} />),
};

export const FirstRunViewsAlone: Story = {
  render: () =>
    page(
      <FirstRun listsOn={false} archivedAsked={false} onShowArchived={fn()} />,
    ),
};

export const NothingMatched: Story = {
  render: () =>
    page(
      <NoHits
        cut={{ q: "zzz", type: "all", archived: false }}
        onUndone={fn()}
      />,
    ),
};
