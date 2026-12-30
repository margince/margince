/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  beginModelCall,
  endModelCall,
  modelCallsInFlight,
} from "../api/model-inflight";
import type { components } from "../api/schema";
import { homeDealsKeyFor } from "../lib/homedeals";
import { watchStartedAiRun } from "../lib/startedairuns";
import { useAiActivity } from "./ai-activity";
import { displayedKinds, speak } from "./ai-activity-speak";

// What the rail asks the runner, and how often. Three things here can only be
// wrong invisibly, which is why each has its own case: a poll left running for
// a tab nobody is looking at, a cached `running` row that keeps the status light
// on after the run has finished, and an unanswered read reported as "at rest"
// rather than as absent.

type AiActivityItem = components["schemas"]["AiActivityItem"];
type AiActivity = components["schemas"]["AiActivity"];

// FE-PARAM-1's window, mirrored here on purpose: the app's client serves a
// cached body for this long, so a mount-time refetch alone cannot explain a
// read that lands the moment the tab returns.
const STALE_TIME_MS = 30_000;

// The hook's own two periods, mirrored so a case says which one it is proving
// rather than repeating a bare number that could mean either.
const POLL_LIVE_MS = 3_000;
const START_WATCH_MS = 30_000;

const A_RUN: AiActivityItem = {
  id: "3f1c0a2e-0000-4000-8000-000000000001",
  kind: "morning_brief",
  state: "running",
  started_at: "2026-08-21T05:00:00Z",
};

function activity(running: readonly AiActivityItem[]): AiActivity {
  return {
    as_of: "2026-08-21T05:00:01Z",
    running: [...running],
    recent: [],
    faults: [],
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/** Whether the tab is hidden, read by the hook through `document.hidden`. */
let hidden = false;

/**
 * The client the mounted hook reads through, rebuilt per case.
 *
 * Module-scoped rather than minted inside `wrapper`, because `watchStartedAiRun`
 * is given a client by its caller and a case has to hand it the SAME one the
 * hook is reading through — a start reported against some other client would
 * refetch nothing and prove nothing.
 */
let client: QueryClient;

function wrapper({ children }: { children: ReactNode }) {
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

/**
 * Mounts the hook against a counted fetch stub.
 *
 * `answer` is called once per read so a test can count reads and change what
 * the runner says between them.
 */
function mount(answer: () => Response | Promise<Response>) {
  const reads: string[] = [];
  const urls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      reads.push(new URL(request.url).pathname);
      urls.push(request.url);
      return answer();
    }),
  );
  const { result, unmount } = renderHook(() => useAiActivity(), { wrapper });
  return { result, unmount, reads, urls };
}

/** Lets every timer up to `ms` fire, and every promise they start settle. */
async function advance(ms: number): Promise<void> {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

/** The browser event the hook listens for, with the flag it reads set first. */
async function setTabHidden(value: boolean): Promise<void> {
  hidden = value;
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
  });
}

beforeEach(() => {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false, staleTime: STALE_TIME_MS } },
  });
  hidden = false;
  Object.defineProperty(document, "hidden", {
    configurable: true,
    get: () => hidden,
  });
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  // The in-flight count is module state every case in this file shares. A case
  // that fails between its begin and its end would otherwise hand the next case
  // an agent already asking, and the failure would name the wrong test.
  while (modelCallsInFlight() > 0) {
    endModelCall();
  }
  // The listener-registry case spies on document itself, which would otherwise
  // outlive its test.
  vi.restoreAllMocks();
  Reflect.deleteProperty(document, "hidden");
});

it("refreshes Home once when the feed first reports a completed review", async () => {
  const key = homeDealsKeyFor("seller");
  client.setQueryData(key, {});
  const feed = activity([]);
  mount(() => jsonResponse(feed));
  await advance(10);
  expect(client.getQueryState(key)?.isInvalidated).toBe(false);
  feed.recent = [{ ...A_RUN, kind: "home_review", state: "done" }];
  await advance(STALE_TIME_MS);
  expect(client.getQueryState(key)?.isInvalidated).toBe(true);
  client.setQueryData(key, {});
  await advance(STALE_TIME_MS);
  expect(client.getQueryState(key)?.isInvalidated).toBe(false);
});

describe("the cadence", () => {
  it("resolves an unnamed task in the reader locale and preserves the mail subject", async () => {
    const task: AiActivityItem = {
      ...A_RUN,
      kind: "summarize",
      subject_type: "activity",
      subject_id: "task",
    };
    const mail = {
      ...task,
      subject_id: "mail",
      subject_label: "Original mail",
    };
    let first = true;
    const { result, reads, unmount } = mount(() => {
      const feed = first;
      first = false;
      return feed
        ? jsonResponse(activity([task, mail]))
        : jsonResponse({
            kind: "task",
            subject: "raw",
            system_display: { locale: "en", subject: "Review lead" },
          });
    });
    await advance(100);
    await advance(100);
    expect(result.current.running.map((item) => item.subject_label)).toEqual([
      "Review lead",
      "Original mail",
    ]);
    expect(reads).toHaveLength(2);
    unmount();
  });
  it("polls fast while a run is live", async () => {
    const { result, reads } = mount(() => jsonResponse(activity([A_RUN])));

    await advance(0);
    expect(reads).toEqual(["/v1/me/ai-activity"]);
    expect(result.current.working).toBe(true);

    await advance(3_000);
    expect(reads).toHaveLength(2);
  });

  it("polls slowly when nothing is running", async () => {
    const { result, reads } = mount(() => jsonResponse(activity([])));

    await advance(0);
    expect(reads).toHaveLength(1);
    expect(result.current.working).toBe(false);

    // The live cadence has passed several times over and asked nothing.
    await advance(29_000);
    expect(reads).toHaveLength(1);

    await advance(1_000);
    expect(reads).toHaveLength(2);
  });
});

// A durable run answers 202 and reaches the feed through the outbox, so it is
// never in the read fired on that 202. These cases are the difference between
// looking for it and waiting for it.
describe("a run this tab started", () => {
  it("polls fast while the feed does not carry it yet", async () => {
    const { reads } = mount(() => jsonResponse(activity([])));
    await advance(0);

    await act(async () => {
      watchStartedAiRun(client);
    });
    // The read on the press itself, which the projection cannot have answered.
    await advance(0);
    const onThePress = reads.length;

    await advance(POLL_LIVE_MS);
    expect(reads.length).toBe(onThePress + 1);
  });

  it("reports the run inside the watch rather than at the idle poll", async () => {
    let projected = false;
    const { result } = mount(() =>
      jsonResponse(activity(projected ? [A_RUN] : [])),
    );
    await advance(0);

    await act(async () => {
      watchStartedAiRun(client);
    });
    // The read on the press, which the outbox cannot have beaten.
    await advance(0);
    expect(result.current.working).toBe(false);

    // The relay, the bus and the projection's upsert have all happened by the
    // time the watch's own reads come round — which is the whole point of it,
    // and the difference this case measures is against the idle period below.
    projected = true;
    await advance(POLL_LIVE_MS * 2);
    expect(result.current.working).toBe(true);
  });

  it("gives up on a start the feed never carried", async () => {
    const { reads } = mount(() => jsonResponse(activity([])));
    await advance(0);
    await act(async () => {
      watchStartedAiRun(client);
    });
    await advance(0);

    await advance(START_WATCH_MS);
    const watched = reads.length;

    // Back to the idle cadence: one live period buys no read at all.
    await advance(POLL_LIVE_MS);
    expect(reads).toHaveLength(watched);
  });

  it("re-arms on a second start rather than expiring on the first's clock", async () => {
    const { reads } = mount(() => jsonResponse(activity([])));
    await advance(0);
    await act(async () => {
      watchStartedAiRun(client);
    });
    await advance(0);

    // Late in the first watch, a second run is started.
    await advance(START_WATCH_MS - POLL_LIVE_MS);
    await act(async () => {
      watchStartedAiRun(client);
    });
    await advance(0);
    // Past where the first watch would have ended.
    await advance(POLL_LIVE_MS * 2);
    const watched = reads.length;

    await advance(POLL_LIVE_MS);
    expect(reads.length).toBeGreaterThan(watched);
  });
});

describe("the visibility pause", () => {
  it("stops polling while the tab is hidden", async () => {
    const { reads } = mount(() => jsonResponse(activity([A_RUN])));
    await advance(0);
    expect(reads).toHaveLength(1);

    await setTabHidden(true);
    await advance(60_000);

    expect(reads).toHaveLength(1);
  });

  it("refetches the moment the tab comes back, without waiting for the interval", async () => {
    let running: readonly AiActivityItem[] = [A_RUN];
    const { result, reads } = mount(() => jsonResponse(activity(running)));
    await advance(0);
    expect(result.current.working).toBe(true);

    await setTabHidden(true);
    // The run finishes while nobody is looking, so the cached body the query
    // still holds is the one thing that could keep the light on.
    running = [];
    await setTabHidden(false);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });

    // No interval has elapsed and the cached body is still inside FE-PARAM-1's
    // window, so this second read exists only because returning to the tab
    // asked for it.
    expect(reads).toHaveLength(2);
    expect(result.current.working).toBe(false);
    expect(result.current.running).toEqual([]);
  });

  it("releases the very listener it registered, when the caller unmounts", async () => {
    // Asserted against the listener registry rather than against a read count,
    // because a read count cannot see this leak: the query unsubscribes its own
    // observer on unmount, so a listener left behind fetches nothing extra and
    // looks exactly like a listener that was removed. What it does do is keep
    // this hook's state setter alive across every route change for the life of
    // the document, and the registry is where that is visible.
    const added = vi.spyOn(document, "addEventListener");
    const removed = vi.spyOn(document, "removeEventListener");
    const { unmount } = mount(() => jsonResponse(activity([A_RUN])));
    await advance(0);

    const registered = added.mock.calls
      .filter(([type]) => type === "visibilitychange")
      .map(([, listener]) => listener);
    expect(registered).not.toHaveLength(0);

    unmount();

    // toContain compares functions by identity, so removing SOME other
    // listener, or a fresh closure with the same body, does not satisfy this.
    const released = removed.mock.calls
      .filter(([type]) => type === "visibilitychange")
      .map(([, listener]) => listener);
    for (const listener of registered) {
      expect(released).toContain(listener);
    }
  });
});

describe("a read that has not answered", () => {
  it("reports not-working while the read is pending", async () => {
    const { result } = mount(() => new Promise<Response>(() => {}));

    await advance(0);

    expect(result.current.working).toBe(false);
    expect(result.current.running).toEqual([]);
    expect(result.current.recent).toEqual([]);
  });

  it("reports not-working when the read fails", async () => {
    const { result } = mount(() =>
      jsonResponse({ title: "unavailable", status: 503 }, 503),
    );

    await advance(0);

    expect(result.current.working).toBe(false);
    expect(result.current.running).toEqual([]);
  });

  // A 200 that is not the shape the contract promises is an absent read too.
  // The rail draws this hook's result in the app chrome, so a body without
  // `running` must report nothing rather than throw the whole section away.
  it("reports not-working when the body carries no lists at all", async () => {
    const { result } = mount(() => jsonResponse({}));

    await advance(0);

    expect(result.current.working).toBe(false);
    expect(result.current.running).toEqual([]);
    expect(result.current.recent).toEqual([]);
  });

  // The SAME off-contract body, read a second time — by the cadence callback,
  // which is the other place this hook reaches into the cached body. It runs
  // inside react-query's own timer rather than inside render, so a throw there
  // does not surface as a failed render: it silently ends the polling, and a
  // rail that has stopped asking is indistinguishable from an agent at rest.
  // Hence the assertion is that the read KEEPS HAPPENING, on the idle cadence.
  it("keeps asking on the idle cadence when the body carries no lists", async () => {
    const { reads } = mount(() => jsonResponse({}));

    await advance(0);
    expect(reads).toHaveLength(1);

    // The live cadence has passed nine times over and asked nothing, because an
    // absent list is not a live run.
    await advance(29_000);
    expect(reads).toHaveLength(1);

    await advance(1_000);
    expect(reads).toHaveLength(2);
  });
  // A stalled occurrence is still IN the running list — the reader has to see
  // it, and it has not settled — but it must not drive the chrome that says the
  // AI is busy. The two would otherwise contradict each other on one screen: a
  // line reading "it may have stopped" under an orb pulsing "still going".
  it("does not count a stalled occurrence as working", async () => {
    const { result, unmount } = mount(() =>
      Response.json(activity([{ ...A_RUN, state: "stalled" }])),
    );
    await advance(0);
    expect(result.current.running).toHaveLength(1);
    expect(result.current.working).toBe(false);
    unmount();
  });
});

// The rail asks for the kinds it draws, in the shape the server parses.
//
// Both halves are keyed on one wire spelling and only one of them is TypeScript,
// so a mismatch is silent in exactly one direction: the server reads fewer kinds
// than were asked for and answers 200 with a shorter feed. `explode: true` means
// one `kinds=` per value, and this is the half of that agreement a frontend test
// can hold — the other half is an integration case against the real handler.
describe("the kinds filter", () => {
  it("names each displayed kind as its own query parameter", async () => {
    const { urls } = mount(() => jsonResponse(activity([])));
    await advance(0);

    const asked = new URL(urls[0]).searchParams.getAll("kinds");
    expect(
      asked,
      "the rail asked for no kinds, so the server's bounds fall on the whole record",
    ).not.toEqual([]);
    expect(asked).toEqual(displayedKinds());
  });

  it("asks for nothing it cannot draw", async () => {
    const { urls } = mount(() => jsonResponse(activity([])));
    await advance(0);

    for (const kind of new URL(urls[0]).searchParams.getAll("kinds")) {
      expect(speak({ kind, state: "done" }, (key) => key)).not.toBeNull();
    }
  });
});

// This tab's own ask, which is the half of the fact the feed cannot deliver in
// time. The projection is written from an event the router publishes, so there
// is a window between the button and the feed in which the agent is working and
// the poll has not looked; at the idle cadence that window was thirty seconds,
// which is longer than most of the tasks a contact triggers and then waits on.
describe("the reader's own ask", () => {
  it("reports the agent as asked the moment a model call opens", async () => {
    const { result } = mount(() => jsonResponse(activity([])));
    await advance(0);
    expect(result.current.asking).toBe(false);

    await act(async () => {
      beginModelCall();
    });

    expect(result.current.asking).toBe(true);

    // The count is module state shared by every test in this file, so an ask
    // left open here would report the NEXT test's agent as busy.
    await act(async () => {
      endModelCall();
    });
  });

  it("holds the ask long enough to be seen after the call answers", async () => {
    const { result } = mount(() => jsonResponse(activity([])));
    await advance(0);
    await act(async () => {
      beginModelCall();
    });

    // The offline fake model answers in about this long, so an ask reported
    // only for the life of its request would never be drawn at all.
    await advance(100);
    await act(async () => {
      endModelCall();
    });
    await advance(500);
    expect(result.current.asking).toBe(true);

    await advance(400);
    expect(result.current.asking).toBe(false);
  });

  it("reads the feed at both ends of a call rather than waiting for a poll", async () => {
    const { reads } = mount(() => jsonResponse(activity([])));
    await advance(0);
    expect(reads).toHaveLength(1);

    // The occurrence appears when the request leaves.
    await act(async () => {
      beginModelCall();
    });
    await advance(0);
    expect(reads).toHaveLength(2);

    // It settles when the request answers, and waiting out the linger first
    // would put the settled line on screen most of a second late.
    await act(async () => {
      endModelCall();
    });
    await advance(0);
    expect(reads).toHaveLength(3);
  });

  // The floor is for a call the feed never caught up with. Once the feed
  // carries the settled run, the idle line names it, and a bare "working" held
  // over that line would be the presentation contradicting the record.
  it("yields the linger the moment the feed carries the settled run", async () => {
    let settled = false;
    const { result } = mount(() =>
      jsonResponse(
        settled
          ? {
              as_of: "2026-08-21T05:00:01Z",
              running: [],
              recent: [
                {
                  ...A_RUN,
                  kind: "draft_reply",
                  state: "done",
                  finished_at: "2026-08-21T05:00:01Z",
                },
              ],
            }
          : activity([]),
      ),
    );
    await advance(0);
    await act(async () => {
      beginModelCall();
    });
    await advance(0);

    settled = true;
    await act(async () => {
      endModelCall();
    });
    // The end-edge read answers, and that is enough: no 900ms wait.
    await advance(0);
    expect(result.current.asking).toBe(false);
  });

  it("polls fast while an ask is open and the feed still reports nothing", async () => {
    const { reads } = mount(() => jsonResponse(activity([])));
    await advance(0);
    await act(async () => {
      beginModelCall();
    });
    // The edge read above.
    await advance(0);
    const beforeCadence = reads.length;

    await advance(3_000);
    expect(reads.length).toBeGreaterThan(beforeCadence);

    await act(async () => {
      endModelCall();
    });
  });
});

// The total counts live work of EVERY kind, past the filter and the bound, so
// the rail can say the AI is busy with work its list will never carry.
describe("the live total", () => {
  it("claims no unnamed work until the read answers", async () => {
    let answer: (response: Response) => void = () => {};
    const { result } = mount(
      () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    );
    await advance(0);
    expect(result.current.unnamed).toBe(false);

    answer(jsonResponse({ ...activity([]), live_total: 3 }));
    await advance(0);
    expect(result.current.unnamed).toBe(true);
  });

  it("reports working when the feed lists nothing but work is live", async () => {
    const { result, reads } = mount(() =>
      jsonResponse({ ...activity([]), live_total: 1 }),
    );
    await advance(0);
    expect(result.current.running).toEqual([]);
    expect(result.current.working).toBe(true);

    // And the cadence follows it, so the pulse ends with the work.
    await advance(POLL_LIVE_MS);
    expect(reads).toHaveLength(2);
  });

  it("names no work beyond the rows when the total matches them", async () => {
    const { result } = mount(() =>
      jsonResponse({ ...activity([A_RUN]), live_total: 1 }),
    );
    await advance(0);
    expect(result.current.unnamed).toBe(false);
  });

  // The server counts work within its lease, so a stalled row is listed but
  // never in the total: it does not pulse, and it hides no live run beside it.
  it("does not pulse for a listed stalled row, which the total leaves out", async () => {
    const stalled: AiActivityItem = { ...A_RUN, state: "stalled" };
    const { result } = mount(() =>
      jsonResponse({ ...activity([stalled]), live_total: 0 }),
    );
    await advance(0);
    expect(result.current.working).toBe(false);
    expect(result.current.unnamed).toBe(false);
  });

  it("still pulses for live work of another kind beside a stalled row", async () => {
    const stalled: AiActivityItem = { ...A_RUN, state: "stalled" };
    const { result } = mount(() =>
      jsonResponse({ ...activity([stalled]), live_total: 1 }),
    );
    await advance(0);
    expect(result.current.unnamed).toBe(true);
    expect(result.current.working).toBe(true);
  });
});

// The exact answer an intermediary sends in place of the feed: a bodiless 202.
function challenge(): Response {
  return new Response(null, {
    status: 202,
    headers: {
      "content-type": "text/html; charset=UTF-8",
      "x-amzn-waf-action": "challenge",
    },
  });
}

// A poll's answer reaches the hook a few timer turns after the request leaves.
async function settle(): Promise<void> {
  await advance(1_000);
}

describe("a feed an intermediary challenged", () => {
  it("reports an absent read, then the feed once it answers", async () => {
    const answers = [challenge, () => jsonResponse(activity([A_RUN]))];
    const { result, reads } = mount(() => (answers.shift() ?? challenge)());

    await settle();
    expect(result.current.answered).toBe(false);
    expect(result.current.working).toBe(false);
    // Not retried behind the reader's back, so a standing challenge is asked once.
    expect(reads).toHaveLength(1);

    await advance(30_000);

    expect(reads).toHaveLength(2);
    expect(result.current.answered).toBe(true);
    expect(result.current.working).toBe(true);
  });

  it("keeps the last answer through a challenged poll", async () => {
    const answers = [
      () => jsonResponse(activity([A_RUN])),
      challenge,
      () => jsonResponse(activity([])),
    ];
    const { result, reads } = mount(() => (answers.shift() ?? challenge)());

    await settle();
    await advance(POLL_LIVE_MS);
    expect(reads).toHaveLength(2);
    expect(result.current.running).toEqual([A_RUN]);

    await advance(POLL_LIVE_MS);

    expect(reads).toHaveLength(3);
    expect(result.current.working).toBe(false);
  });
});
