/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { ViewerZoneProvider } from "../lib/viewerzone";
import { activityTimeline } from "./activitytimeline";
import { PENDING_DELIVERY_POLL_MS, useRecordTimeline } from "./recordtimeline";
import { GroupedTimelineList } from "./timeline";
import { groupChronology } from "./timelinegroups";

type Activity = components["schemas"]["Activity"];
type ActivityPage = components["schemas"]["ActivityListResponse"];
type DeliveryState = NonNullable<Activity["message_delivery"]>["state"];

const ZONE = "Asia/Ho_Chi_Minh";

function reply(state: DeliveryState): Activity {
  return {
    id: "reply",
    kind: "message",
    channel_provider: "telegram",
    direction: "outbound",
    body: "Here is the list.",
    thread_key: "telegram:1:2",
    occurred_at: "2026-08-12T09:00:00Z",
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-12T09:00:00Z",
    updated_at: "2026-08-12T09:00:00Z",
    message_delivery: { state },
  } as Activity;
}

// The worker delivers after the send answered: each read answers the next state.
function deliveries(states: DeliveryState[]) {
  const calls: string[] = [];
  const fetcher = vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    calls.push(url);
    const state = states[Math.min(calls.length - 1, states.length - 1)];
    return new Response(
      JSON.stringify({ data: [reply(state)], page: { has_more: false } }),
      { status: 200, headers: { "Content-Type": "application/json" } },
    );
  });
  return { fetcher, calls };
}

// A composite read's newest page, whose older rows Load more continues.
const SEED: ActivityPage = {
  data: [
    {
      ...reply("sent"),
      id: "newer",
      kind: "note",
      body: "Newer note.",
      channel_provider: undefined,
      thread_key: undefined,
      message_delivery: undefined,
    },
  ],
  page: { has_more: true, next_cursor: "c-1" },
};

function History({ firstPage }: Readonly<{ firstPage?: ActivityPage }>) {
  const timeline = useRecordTimeline("deal", "d-1", { firstPage });
  const entries = activityTimeline(timeline.activities, "human:u-1");
  return (
    <>
      <GroupedTimelineList
        groups={groupChronology(entries, timeline.hasNextPage)}
        zone={ZONE}
      />
      <button type="button" onClick={() => timeline.fetchNextPage()}>
        Load more
      </button>
    </>
  );
}

function mount(firstPage?: ActivityPage) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={ZONE}>
          <History firstPage={firstPage} />
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("a sent message still waiting to send", () => {
  it("reads again until the delivery settles, then stops", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const feed = deliveries(["pending", "sent"]);
    vi.stubGlobal("fetch", feed.fetcher);
    mount();
    expect(await screen.findByText(/waiting to send/)).toBeTruthy();

    await act(() => vi.advanceTimersByTimeAsync(PENDING_DELIVERY_POLL_MS));
    await vi.waitFor(() => {
      expect(screen.queryByText(/waiting to send/)).toBeNull();
    });
    expect(feed.calls).toHaveLength(2);

    await act(() => vi.advanceTimersByTimeAsync(PENDING_DELIVERY_POLL_MS * 3));
    expect(feed.calls).toHaveLength(2);
  });

  it("reads again a waiting message on a page Load more fetched under a seed", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const feed = deliveries(["pending", "sent"]);
    vi.stubGlobal("fetch", feed.fetcher);
    mount(SEED);
    expect(screen.getByText("Newer note.")).toBeTruthy();
    expect(feed.calls).toHaveLength(0);

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    });
    expect(await screen.findByText(/waiting to send/)).toBeTruthy();

    await act(() => vi.advanceTimersByTimeAsync(PENDING_DELIVERY_POLL_MS));
    await vi.waitFor(() => {
      expect(screen.queryByText(/waiting to send/)).toBeNull();
    });
    expect(feed.calls).toHaveLength(2);
    expect(feed.calls[1]).toContain("cursor=c-1");
  });

  it("does not read again while nothing waits", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    const feed = deliveries(["sent"]);
    vi.stubGlobal("fetch", feed.fetcher);
    mount();
    expect(await screen.findByText("Here is the list.")).toBeTruthy();

    await act(() => vi.advanceTimersByTimeAsync(PENDING_DELIVERY_POLL_MS * 3));
    expect(feed.calls).toHaveLength(1);
  });
});
