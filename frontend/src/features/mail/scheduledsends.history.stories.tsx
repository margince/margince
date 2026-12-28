// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { useScheduledHistory } from "./scheduledqueue";
import { HistoryPages } from "./scheduledsends.history";
import "./scheduledsends.css";

// History's reads: the first page, the next one, and either failing.
const meta: Meta = {
  title: "Patterns/Scheduled history pages",
  component: HistoryPages,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function Pages() {
  const history = useScheduledHistory(true);
  return (
    <div className="scheduledsends-view">
      <HistoryPages history={history}>
        <p>The rows read so far.</p>
      </HistoryPages>
    </div>
  );
}

const story = (answer: RouteMap[string]) => () => {
  installFetchStub({ "GET /scheduled-sends/history": answer });
  return (
    <StoryProviders>
      <Pages />
    </StoryProviders>
  );
};

const firstPage = () =>
  jsonResponse({ data: [], page: { has_more: true, next_cursor: "next" } });
const down = () => jsonResponse({ title: "Down", status: 503 }, 503);
const never = () => new Promise<Response>(() => {});

async function pressLoadMore(canvasElement: HTMLElement) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: en["list.loadMore"],
    }),
  );
}

export const Loading: Story = { render: story(never) };

export const NotLoaded: Story = { render: story(down) };

export const MoreToLoad: Story = { render: story(firstPage) };

export const LoadingMore: Story = {
  render: story((_, url) =>
    url.searchParams.has("cursor") ? never() : firstPage(),
  ),
  play: async ({ canvasElement }) => {
    // state: the next page is asked for by a press, which no arg makes
    await pressLoadMore(canvasElement);
  },
};

/** The rows stay, and Load more tries again. */
export const NextPageFailed: Story = {
  render: story((_, url) =>
    url.searchParams.has("cursor") ? down() : firstPage(),
  ),
  play: async ({ canvasElement }) => {
    // state: the next page is asked for by a press, which no arg makes
    await pressLoadMore(canvasElement);
    await within(canvasElement).findByText(en["scrollSentinel.failed"]);
  },
};
