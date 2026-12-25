// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { useThreadAudience } from "../../lib/audienceservice";
import {
  NEXT_READER,
  READER,
  signIn,
  undoRefusedForSeat,
} from "../../testing/seat.testkit";
import { steppedClock } from "../../testing/steppedclock";
import type { HeldThread } from "./held-threads";
import { useHeldDecision } from "./held-threads.decide";

// What a decision tells the reader, and what happens to an Undo already on
// offer when an earlier one fails. A newer share of the thread ends an offer.

type Asked = Readonly<{
  share: boolean;
  threads: readonly components["schemas"]["ThreadAudienceTarget"][];
}>;
type Sent = Readonly<{ asked: Asked; answer: (response: Response) => void }>;

// Every batch write in order, each answered only when a test says so.
let sent: Sent[] = [];
let reader: typeof READER | null = READER;

beforeEach(() => {
  sent = [];
  reader = READER;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = input instanceof Request ? input.url : String(input);
      if (url.endsWith("/v1/me")) {
        return reader ? json(reader) : json({}, 502);
      }
      const body = input instanceof Request ? await input.text() : init?.body;
      const asked: Asked = JSON.parse(String(body));
      return new Promise<Response>((answer) => sent.push({ asked, answer }));
    }),
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const refusal = (status: number) => json({ title: "Refused", status }, status);

// The server decided the first `reached` threads and stopped before the rest.
function decided({ share, threads }: Asked, reached = threads.length) {
  return json({
    decided: threads.slice(0, reached).map(({ thread_key }) => ({
      thread_key,
      outcome: {
        messages: 1,
        shared: share,
        held_by_others: 0,
        activity_ids: [],
      },
    })),
    skipped: [],
    unfinished: threads.slice(reached).map(({ thread_key }) => thread_key),
  });
}

const decidedOne = ({ share }: Asked) =>
  json({ messages: 1, shared: share, held_by_others: 0, activity_ids: [] });

const row = (thread_key: string): HeldThread => ({
  thread_key,
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
});

function renderDecision() {
  const client = signIn(new QueryClient());
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {children}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { result } = renderHook(
    () => ({
      list: useHeldDecision(),
      email: useThreadAudience({ invalidate: () => [] }),
    }),
    { wrapper },
  );
  return {
    client,
    decide: (keys: string[], share: boolean) =>
      act(() => {
        void result.current.list.run(keys.map(row), share);
      }),
    // The same decision, made on an email of the thread instead of in the list.
    decideOnEmail: (threadKey: string, share: boolean, onBehalfOf?: string) =>
      act(() => result.current.email.mutate({ threadKey, share, onBehalfOf })),
    refused: () => result.current.list.error,
  };
}

async function answer(at: number, response: (asked: Asked) => Response) {
  await waitFor(() => expect(sent.length).toBeGreaterThan(at));
  const write = sent[at];
  if (!write) throw new Error(`no write number ${at}`);
  await act(async () => write.answer(response(write.asked)));
}

/** Presses Undo and waits for its write, which leaves once the seat is checked. */
async function pressUndo(user: ReturnType<typeof steppedClock>) {
  const writes = sent.length;
  await user.click(await button(en["common.undo"]));
  await waitFor(() => expect(sent).toHaveLength(writes + 1));
}

const button = (name: string) => screen.findByRole("button", { name });
const toastDot = () => screen.getByRole("status").querySelector(".dot");

const keptKeys = (at: number) => {
  expect(sent[at]?.asked.share).toBe(false);
  return sent[at]?.asked.threads.map((thread) => thread.thread_key);
};

it("keeps nothing private once another member is signed in", async () => {
  const user = steppedClock();
  const { client, decide } = renderDecision();
  decide(["a-1"], true);
  await answer(0, decided);
  reader = NEXT_READER;
  await user.click(await button(en["common.undo"]));

  await undoRefusedForSeat(client);
  expect(sent).toHaveLength(1);
});

describe("an Undo that fails while a newer Undo is on offer", () => {
  it.each([
    {
      failure: "was refused",
      respond: () => refusal(503),
      says: en["heldThreads.notSaved"],
      retries: ["a-1", "a-2"],
    },
    {
      failure: "stopped part way",
      respond: (asked: Asked) => decided(asked, 1),
      says: "1 was not reached.",
      retries: ["a-2"],
    },
  ])(
    "keeps both messages when it $failure",
    async (failed) => {
      const user = steppedClock();
      const { decide } = renderDecision();

      decide(["a-1", "a-2"], true);
      await answer(0, decided);
      await pressUndo(user);
      decide(["b"], true);
      await answer(2, decided);
      await button(en["common.undo"]);

      await answer(1, failed.respond);
      const retry = await button(en["common.retry"]);
      expect(screen.getByRole("status")).toHaveTextContent(failed.says);
      const failureDot = toastDot();

      await user.click(retry);
      await waitFor(() => expect(sent).toHaveLength(4));
      expect(keptKeys(3)).toEqual(failed.retries);

      await user.click(screen.getByRole("button", { name: en["common.undo"] }));
      await waitFor(() => expect(sent).toHaveLength(5));
      expect(keptKeys(4)).toEqual(["b"]);
      expect(failureDot).toHaveClass("toast-dot-danger");
    },
    // Nine waits in turn, one more than the default ceiling covers.
    40_000,
  );

  it("keeps the Retry when a newer share offers its own Undo", async () => {
    const user = steppedClock();
    const { decide } = renderDecision();
    decide(["a"], true);
    await answer(0, decided);
    await user.click(await button(en["common.undo"]));
    await answer(1, () => refusal(503));
    await button(en["common.retry"]);

    decide(["b"], true);
    await answer(2, decided);
    expect(await button(en["common.retry"])).toBeInTheDocument();
    await user.click(await button(en["common.close"]));
    expect(await button(en["common.undo"])).toBeInTheDocument();
  });
});

describe("an offer to keep a thread private, once it is shared again", () => {
  // Shares the threads, then fails the Undo, so a Retry is on offer.
  async function failUndo(
    decide: (keys: string[], share: boolean) => void,
    user: ReturnType<typeof steppedClock>,
    keys: string[],
    failure = () => refusal(503),
  ) {
    decide(keys, true);
    await answer(0, decided);
    await user.click(await button(en["common.undo"]));
    await answer(1, failure);
    return button(en["common.retry"]);
  }

  it("offers it after a proxy's empty 403, which the server never saw", async () => {
    const user = steppedClock();
    const { decide } = renderDecision();

    const retry = await failUndo(
      decide,
      user,
      ["a"],
      () => new Response(null, { status: 403 }),
    );

    expect(retry).toBeVisible();
  });

  it("takes the Retry off screen", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    await failUndo(decide, user, ["a"]);

    decideOnEmail("a", true);
    await answer(2, decidedOne);
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  });

  it("takes the Retry of a failed seat check off screen", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    decide(["a"], true);
    await answer(0, decided);
    reader = null;
    await user.click(await button(en["common.undo"]));
    await button(en["common.retry"]);

    decideOnEmail("a", true);
    await answer(1, decidedOne);
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  });

  it("takes an Undo off screen too", async () => {
    steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    decide(["a"], true);
    await answer(0, decided);
    await button(en["common.undo"]);

    decideOnEmail("a", true);
    await answer(1, decidedOne);
    await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  });

  it("retries only the threads not shared again", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    const retry = await failUndo(decide, user, ["a", "b"]);

    decideOnEmail("a", true);
    await answer(2, decidedOne);
    await user.click(retry);
    await waitFor(() => expect(sent).toHaveLength(4));
    expect(keptKeys(3)).toEqual(["b"]);
  });

  it("keeps the Retry when the newer share fails", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    const retry = await failUndo(decide, user, ["a"]);

    decideOnEmail("a", true);
    await answer(2, () => refusal(503));
    expect(retry).toBeInTheDocument();
  });

  it("keeps the Retry when the newer share is of a colleague's hold", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    const retry = await failUndo(decide, user, ["a"]);

    decideOnEmail("a", true, "11111111-1111-4111-8111-111111111111");
    await answer(2, decidedOne);
    expect(retry).toBeInTheDocument();
  });

  it.each([503, 403])(
    "says nothing when the older write fails last with %i, and leaves another Undo",
    async (status) => {
      const user = steppedClock();
      const { decide, decideOnEmail, refused } = renderDecision();
      decide(["a"], true);
      await answer(0, decided);
      await pressUndo(user);
      decide(["b"], true);
      await answer(2, decided);
      decideOnEmail("a", true);
      await answer(3, decidedOne);

      await answer(1, () => refusal(status));
      expect(refused()).toBeNull();
      await user.click(await button(en["common.undo"]));
      await waitFor(() => expect(sent).toHaveLength(5));
      expect(keptKeys(4)).toEqual(["b"]);
      expect(screen.queryByText(en["heldThreads.notSaved"])).toBeNull();
    },
  );

  // The two writes can land in either order, so the thread may be open now.
  it("offers Undo for a share that answers after a newer keep", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    decide(["a"], true);
    decideOnEmail("a", false);
    await answer(1, decidedOne);

    await answer(0, decided);
    await user.click(await button(en["common.undo"]));
    await waitFor(() => expect(sent).toHaveLength(3));
    expect(keptKeys(2)).toEqual(["a"]);
  });

  it("offers Undo for a late share when a keep is newer than a second share", async () => {
    const user = steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    decide(["a"], true);
    decideOnEmail("a", true);
    await answer(1, decidedOne);
    decideOnEmail("a", false);
    await answer(2, decidedOne);

    await answer(0, decided);
    await user.click(await button(en["common.undo"]));
    await waitFor(() => expect(sent).toHaveLength(4));
    expect(keptKeys(3)).toEqual(["a"]);
  });

  it("still reports what an older share did not reach", async () => {
    steppedClock();
    const { decide, decideOnEmail } = renderDecision();
    decide(["a", "b"], true);
    decideOnEmail("a", true);
    await answer(1, decidedOne);

    await answer(0, (asked) => decided(asked, 1));
    expect(await screen.findByRole("status")).toHaveTextContent(
      "1 was not reached.",
    );
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("what a decision's message offers", () => {
  it("keeps a refusal for good on screen, without a Retry", async () => {
    steppedClock();
    const { decide } = renderDecision();
    decide(["a"], false);
    await answer(0, () => refusal(403));
    expect(await screen.findByRole("status")).toHaveTextContent(
      en["heldThreads.notSaved"],
    );
    expect(toastDot()).toHaveClass("toast-dot-danger");
    expect(
      screen.queryByRole("button", { name: en["common.retry"] }),
    ).toBeNull();

    act(() => vi.advanceTimersByTime(60_000));
    expect(screen.getByRole("status")).toHaveTextContent(
      en["heldThreads.notSaved"],
    );
  });

  it("confirms a finished keep without a verb", async () => {
    steppedClock();
    const { decide } = renderDecision();
    decide(["a"], false);
    await answer(0, decided);
    await screen.findByRole("status");
    expect(toastDot()).toHaveClass("toast-dot-success");
    expect(screen.queryByRole("button")).toBeNull();
  });

  // Its verb is an Undo, so a newer share's Undo still takes its place.
  it("keeps a share that stopped part way an ordinary Undo", async () => {
    steppedClock();
    const { decide } = renderDecision();
    decide(["a-1", "a-2"], true);
    await answer(0, (asked) => decided(asked, 1));
    await button(en["common.undo"]);
    expect(toastDot()).toHaveClass("toast-dot-success");

    decide(["b"], true);
    await answer(1, decided);
    await waitFor(() =>
      expect(screen.getByRole("status")).not.toHaveTextContent("not reached"),
    );
  });
});
