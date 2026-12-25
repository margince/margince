// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  answerSession,
  NEXT_READER,
  nextReaderSeen,
  READER,
  signIn,
} from "../../testing/seat.testkit";
import { day, jsonResponse, row, stub } from "../../testing/worklist.testkit";
import { WorklistScreen } from "./worklist";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// Setting a quiet contact aside, and putting them back.
//
// Nobody is waiting on a lapsed relationship, which is exactly why the row kept
// coming back: there was no way to say "not this one, not now".

describe("a contact the reader is not chasing", () => {
  it("is set aside for a month, and can be put back", async () => {
    stub(
      day({
        optional_relationships: [
          row({
            id: "01a05500-0000-7000-8000-0000000000p1",
            source: "relationship_decay",
            title: "Kirsten Vogel",
            actions: ["open", "dismiss"],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
      }),
    );
    answerSession(() => READER);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", { name: en["worklist.verb.dismiss"] }),
    );

    // THIRTY days, chosen here rather than asked of the reader: a picker would
    // ask a rep to predict when a quiet relationship becomes worth chasing.
    await waitFor(async () => {
      expect(await dismissal()).toEqual({
        method: "PUT",
        body: { days: 30 },
      });
    });

    await user.click(
      await screen.findByRole("button", {
        name: en["worklist.verb.dismissUndo"],
      }),
    );

    // The undo is a DELETE, not a second dismissal with a shorter span.
    await waitFor(async () => {
      expect((await dismissal())?.method).toBe("DELETE");
    });
  });

  // The SERVER decides whether the verb is offered, and the row only draws what
  // it was given. Without this the row would show a control on every lapsed
  // contact, including the ones a future rule withholds it from — and the test
  // above cannot see that, because its own fixture always sends the verb.
  it("is offered no way to be set aside when the server withholds the verb", async () => {
    stub(
      day({
        queue: [
          row({
            id: "0199f5c0-0000-7000-8000-000000000d01",
            source: "relationship_decay",
            title: "Kirsten Vogel",
            actions: ["open"],
          }),
        ],
        summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
      }),
    );
    renderUnderAToastRegion();

    // Waited for, not asked once: the row arrives asynchronously, so a bare
    // absence check passes against a queue that has not rendered yet.
    expect(
      await screen.findByText("No recent contact with Kirsten Vogel"),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["worklist.verb.dismiss"] }),
    ).toBeNull();
  });

  // A REFUSED undo has to say so, and the row is gone by the time it is
  // pressed.
  //
  // The dismissal removes the contact from the lane, so the component that
  // owns the Undo button is unmounted before the reader can press it. A
  // per-call `onError` hangs off that component's React Query observer and is
  // dropped with it, so the failure reached nobody: the reader pressed the one
  // control that undoes their misclick, it was refused, and the screen said
  // nothing while the contact stayed hidden for a month.
  //
  // The test above cannot see this — its stub answers the same row forever, so
  // the component never unmounts and the dropped callback still fires.
  it("says so when the undo is refused after the row has gone", async () => {
    stubVanishingContact();
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", { name: en["worklist.verb.dismiss"] }),
    );
    // The row is gone: the second read answers an empty day, which is what
    // unmounts the component the callback would have hung off.
    await waitFor(() => {
      expect(
        screen.queryByText("No recent contact with Kirsten Vogel"),
      ).toBeNull();
    });

    await user.click(
      await screen.findByRole("button", {
        name: en["worklist.verb.dismissUndo"],
      }),
    );

    expect(
      await screen.findByText(en["worklist.verb.dismissUndoFailed"]),
    ).toBeTruthy();
  });
});

describe("an Undo pressed once another member is signed in", () => {
  it.each([
    {
      verb: "worklist.verb.dismiss" as const,
      shown: () => DAY_WITH_THE_CONTACT,
    },
    { verb: "worklist.verb.dismissAll" as const, shown: () => QUIET_DAY },
  ])("puts nobody back after $verb", async ({ verb, shown }) => {
    let reader = READER;
    stub(shown());
    answerSession(() => reader);
    const user = userEvent.setup();
    const client = renderUnderAToastRegion();
    const [first] = await screen.findAllByRole("button", { name: en[verb] });
    if (first) await user.click(first);
    const undo = await screen.findByRole("button", {
      name: en["worklist.verb.dismissUndo"],
    });
    reader = NEXT_READER;
    await user.click(undo);

    await nextReaderSeen(client);
    expect((await dismissal())?.method).toBe("PUT");
  });
});

describe("a relationship the reader has decided is over", () => {
  it("is stopped with no end date, and the undo resumes it", async () => {
    stub(DAY_WITH_THE_CONTACT);
    answerSession(() => READER);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", {
        name: en["worklist.verb.stopFollowing"],
      }),
    );
    await waitFor(async () => {
      expect(await dismissal()).toEqual({
        method: "PUT",
        body: { permanent: true },
      });
    });
    expect(await screen.findByText(en["worklist.verb.stopped"])).toBeTruthy();

    await user.click(
      await screen.findByRole("button", {
        name: en["worklist.verb.dismissUndo"],
      }),
    );
    await waitFor(async () => {
      expect((await dismissal())?.method).toBe("DELETE");
    });
  });
});

describe("dismissing every optional reconnection shown", () => {
  it("sets aside exactly the listed contacts in one request", async () => {
    stub(QUIET_DAY);
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", {
        name: en["worklist.verb.dismissAll"],
      }),
    );
    // The row the server offers no dismiss on, and the pinned row in the
    // queue above, stay out of the request.
    await waitFor(async () => {
      expect(await dismissal()).toEqual({
        method: "PUT",
        body: { contact_ids: [QUIET_ONE, QUIET_TWO], days: 30 },
      });
    });
    expect(
      await screen.findByText(en["worklist.verb.dismissedAll"]),
    ).toBeTruthy();
  });

  it("says so when the server refuses the request", async () => {
    stubRefusedDismissAll();
    const user = userEvent.setup();
    renderUnderAToastRegion();

    await user.click(
      await screen.findByRole("button", {
        name: en["worklist.verb.dismissAll"],
      }),
    );
    expect(
      await screen.findByText(en["worklist.verb.dismissAllFailed"]),
    ).toBeTruthy();
  });

  it("is not offered for a single row, which has its own Not now", async () => {
    stub(
      day({
        optional_relationships: [quiet(QUIET_ONE, "Quiet one", true)],
      }),
    );
    renderUnderAToastRegion();

    expect(
      await screen.findByText("No recent contact with Quiet one"),
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["worklist.verb.dismissAll"] }),
    ).toBeNull();
  });
});

const QUIET_ONE = "0199f5c0-0000-7000-8000-000000000d11";
const QUIET_TWO = "0199f5c0-0000-7000-8000-000000000d12";
const PINNED = "0199f5c0-0000-7000-8000-000000000d14";

function quiet(id: string, title: string, dismissible: boolean) {
  return row({
    id,
    source: "relationship_decay",
    category: "relationships",
    title,
    actions: dismissible ? ["open", "dismiss"] : ["open"],
  });
}

const QUIET_DAY = day({
  queue: [quiet(PINNED, "Pinned one", true)],
  optional_relationships: [
    quiet(QUIET_ONE, "Quiet one", true),
    quiet(QUIET_TWO, "Quiet two", true),
    quiet("0199f5c0-0000-7000-8000-000000000d13", "Quiet three", false),
  ],
  summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
});

// The bulk write answers 404 for the whole request, as the server does when
// one listed contact is out of the reader's reach.
function stubRefusedDismissAll() {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("nudge-dismissals")) {
        return new Response(
          JSON.stringify({ title: "Not Found", status: 404 }),
          { status: 404, headers: { "content-type": "application/json" } },
        );
      }
      if (url.split("?")[0].endsWith("/worklist")) {
        return jsonResponse(QUIET_DAY);
      }
      return jsonResponse({ data: [] });
    }),
  );
}

// stubVanishingContact answers the way the server does around a dismissal: the
// contact is on the lane until they are set aside and gone afterwards, and the
// undo is refused.
function stubVanishingContact() {
  let dismissed = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      const method = input instanceof Request ? input.method : "GET";
      if (url.includes("nudge-dismissal")) {
        if (method === "DELETE") {
          // A problem body, the way the server refuses: an empty 403 leaves
          // openapi-fetch nothing to parse into `error`, so the client would
          // read a refusal as a success and the test would prove nothing.
          return new Response(
            JSON.stringify({ title: "Forbidden", status: 403 }),
            { status: 403, headers: { "content-type": "application/json" } },
          );
        }
        dismissed = true;
        return new Response(null, { status: 204 });
      }
      if (url.split("?")[0].endsWith("/worklist")) {
        return jsonResponse(dismissed ? day() : DAY_WITH_THE_CONTACT);
      }
      if (url.endsWith("/v1/me")) return jsonResponse(READER);
      return jsonResponse({ data: [] });
    }),
  );
}

const DAY_WITH_THE_CONTACT = day({
  queue: [
    row({
      id: "0199f5c0-0000-7000-8000-000000000d01",
      source: "relationship_decay",
      title: "Kirsten Vogel",
      actions: ["open", "dismiss"],
    }),
  ],
  summary: { urgent: 0, due: 0, lower_priority: 1, total: 1 },
});

// renderUnderAToastRegion draws the screen the way the shell draws it.
//
// The confirmation this test presses lives in a toast, and renderWorklist
// mounts no region — the testkit is production-shaped for a conformance gate
// that allows one ToastProvider and one ToastRegion and names main.tsx as their
// home. So the region is mounted here, in a file the gate does not scan, the
// same way worklist.taskdone.test.tsx does it.
function renderUnderAToastRegion() {
  const client = signIn(
    new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        // Reclaimed at once: a reader presses Undo after the observer is gone.
        // A kept one would hold an `onError` that production has dropped.
        mutations: { gcTime: 0 },
      },
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <WorklistScreen />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return client;
}

// dismissal is the LAST nudge-dismissal call this render sent.
async function dismissal(): Promise<
  { method: string; body: unknown } | undefined
> {
  const calls = (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls;
  for (let at = calls.length - 1; at >= 0; at--) {
    const [input] = calls[at] as [RequestInfo | URL];
    if (!(input instanceof Request) || !input.url.includes("nudge-dismissal")) {
      continue;
    }
    if (input.method === "DELETE") {
      return { method: "DELETE", body: undefined };
    }
    return { method: input.method, body: await input.clone().json() };
  }
  return undefined;
}
