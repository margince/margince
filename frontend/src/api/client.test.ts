// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { afterEach, describe, expect, it, vi } from "vitest";
import { RequestTimeoutError } from "../lib/connectivity";
import { problemCode } from "../lib/problem";
import {
  ABSENT_PREFERENCE,
  api,
  CACHE_ANSWER_GRACE_MS,
  MODEL_ROUTE_TIMEOUT_MS,
  REQUEST_TIMEOUT_MS,
} from "./client";
import { modelCallsInFlight } from "./model-inflight";

// The spec for the client's deadline. The failure it exists for is the one
// nothing above can see: a request that opens and never answers looks exactly
// like a request still arriving, so `isPending` stays true, no error state is
// ever reached, and the authenticated shell holds its splash with no error, no
// retry and no explanation until the reader reloads the page.
//
// Fake timers throughout: the deadline is minutes long, and a test that waited
// for it would be the slowest one in the suite and would still be measuring the
// runner's mood rather than the client's promise.

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

// A server that accepted the connection and then said nothing — a proxy holding
// it open, a socket that died under a suspended laptop. It settles only for
// whoever aborts it, which is the whole point: without the deadline nobody
// does.
function neverAnswers() {
  return vi.fn((_request: Request, init?: RequestInit) => {
    const signal = init?.signal;
    if (!signal) {
      throw new Error("the client opened a request with no abort signal");
    }
    return new Promise<Response>((_resolve, reject) => {
      signal.addEventListener("abort", () => reject(signal.reason));
    });
  });
}

describe("the api client's request deadline", () => {
  it("turns a request that never answers into an error", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", neverAnswers());
    const read = api.GET("/me");
    const settled = vi.fn();
    // Attached before either assertion so neither outcome can be an unhandled
    // rejection, and so the first assertion is about the promise rather than
    // about how long this test happened to take.
    read.then(settled, settled);

    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS - 1_000);
    expect(settled).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(1_000);
    await expect(read).rejects.toBeInstanceOf(RequestTimeoutError);
  });

  it("names the request that ran out of time, rather than failing anonymously", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", neverAnswers());
    const read = api.GET("/me");
    const reason = read.catch((error: unknown) => error);

    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS);
    // A stall and a refusal are different facts, and the console line an
    // operator reads has to say which one this was and for which request.
    expect(await reason).toMatchObject({
      name: "RequestTimeoutError",
      message: expect.stringContaining("/v1/me"),
    });
  });

  it("drops the deadline when the request answers", async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response("{}", {
            status: 200,
            headers: { "Content-Type": "application/json" },
          }),
      ),
    );
    await api.GET("/me");
    // A timer still armed here would abort a controller nobody is listening to
    // and keep the page awake for the whole deadline after every answered request.
    expect(vi.getTimerCount()).toBe(0);
  });

  // The regression this deadline split exists to fix: a model route used to
  // give up at REQUEST_TIMEOUT_MS, 24.5 minutes before the server's own
  // deadline, so a slow-but-live model answer reached the reader as a stall.
  it("still waits on a model route past REQUEST_TIMEOUT_MS", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("fetch", neverAnswers());
    const draft = api.POST("/contacts/{id}/draft-email", {
      params: { path: { id: "01a0-4cd2" } },
      body: {},
    });
    const settled = vi.fn();
    draft.then(settled, settled);

    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS);
    expect(settled).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(
      MODEL_ROUTE_TIMEOUT_MS - REQUEST_TIMEOUT_MS,
    );
    await expect(draft).rejects.toBeInstanceOf(RequestTimeoutError);
  });
});

describe("the absent preference", () => {
  // Every request the client sent, as the server would receive it.
  function recordRequests(answer: () => Response) {
    const sent: Request[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        sent.push(request);
        return answer();
      }),
    );
    return sent;
  }

  it("asks every read to answer nothing yet as 204, and reads that as no data", async () => {
    const sent = recordRequests(() => new Response(null, { status: 204 }));

    const { data, error, response } = await api.GET("/brief");

    expect(sent[0]?.headers.get("Prefer")).toBe(ABSENT_PREFERENCE);
    expect(response.status).toBe(204);
    expect(data).toBeUndefined();
    expect(error).toBeUndefined();
  });

  it("leaves a write without it", async () => {
    const sent = recordRequests(
      () =>
        new Response("{}", {
          status: 201,
          headers: { "Content-Type": "application/json" },
        }),
    );

    await api.POST("/brief");

    expect(sent[0]?.headers.has("Prefer")).toBe(false);
  });

  it("keeps a preference the caller set itself", async () => {
    const sent = recordRequests(() => new Response(null, { status: 204 }));

    await api.GET("/brief", { headers: { Prefer: "return=minimal" } });

    expect(sent[0]?.headers.get("Prefer")).toBe("return=minimal");
  });
});

describe("a gateway that gave up on the app behind it", () => {
  // 502/503/504 come from the PROXY, not the app, so they carry no RFC 7807
  // body. Every reader of problemDetail then finds no code and falls back to
  // its own generic sentence — which is how a reply draft that ran 45 seconds
  // and had its connection cut reached the screen as "The request failed.
  // Please try again." with nothing in it to act on.
  it("gives a bodiless 502 a problem body the reader can be told about", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(null, { status: 502, statusText: "Bad Gateway" }),
      ),
    );

    const { error, response } = await api.GET("/companies/{id}/dossier", {
      params: { path: { id: "01a0-4cd2" } },
    });

    expect(response.status).toBe(502);
    expect(problemCode(error)).toBe("gateway_unavailable");
    expect(error).toMatchObject({ status: 502 });
  });

  // A gateway status the app DID answer keeps its own body: the server's
  // sentence is always better than one synthesized here.
  it("leaves a 503 the app itself explained alone", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              code: "service_unavailable",
              detail: "upgrading",
            }),
            {
              status: 503,
              headers: { "Content-Type": "application/problem+json" },
            },
          ),
      ),
    );

    const { error } = await api.GET("/companies/{id}/dossier", {
      params: { path: { id: "01a0-4cd2" } },
    });

    expect(error).toMatchObject({ code: "service_unavailable" });
  });

  // An ordinary refusal is untouched.
  it("does not invent a body for a 422", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(JSON.stringify({ code: "validation_error" }), {
            status: 422,
            headers: { "Content-Type": "application/problem+json" },
          }),
      ),
    );

    const { error } = await api.GET("/companies/{id}/dossier", {
      params: { path: { id: "01a0-4cd2" } },
    });

    expect(error).toMatchObject({ code: "validation_error" });
  });

  // The narrowness is the contract, not an accident: surfaces across the app
  // read a bodiless 5xx as an ordinary server fault — the composer branches on
  // a bare 501, the connector screens on a bodiless 503 — and telling those
  // readers "the work may still be running" would be false about a mailer that
  // is simply not wired.
  it("leaves a bodiless 502 on an ordinary route alone", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status: 502 })),
    );

    const { error } = await api.GET("/me");

    expect(error).not.toMatchObject({ code: "gateway_unavailable" });
  });
});

describe("a failure that carried no body", () => {
  const answers = (response: () => Response) =>
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => response()),
    );
  const revoke = () =>
    api.DELETE("/record-links/{id}", { params: { path: { id: "l-1" } } });

  // As a proxy sends one, with a length, and as a stream that ends at once.
  it.each([
    ["no body", 500, null, undefined],
    ["a length of zero", 502, null, { "Content-Length": "0" }],
    ["an empty stream", 503, "", undefined],
  ])(
    "reaches a caller that checks only `error`, with %s",
    async (_, status, body, headers) => {
      answers(() => new Response(body, { status, headers }));

      const { error, response } = await revoke();

      expect(response.status).toBe(status);
      expect(error).toEqual({ type: "about:blank", status, noBody: true });
    },
  );

  it("states no status for a refusal, which a proxy alone would send empty", async () => {
    answers(() => new Response(null, { status: 404 }));

    const { error, response } = await revoke();

    expect(response.status).toBe(404);
    expect(error).toEqual({ type: "about:blank", noBody: true });
  });

  it("keeps the headers, and the reference among them", async () => {
    answers(
      () =>
        new Response(null, {
          status: 429,
          headers: { "Retry-After": "30", "X-Request-Id": "req-7" },
        }),
    );

    const { error, response } = await revoke();

    expect(response.headers.get("Retry-After")).toBe("30");
    expect(error).toMatchObject({ request_id: "req-7" });
  });

  it("leaves a proxy's own page as it came", async () => {
    answers(() => new Response("<html></html>", { status: 500 }));

    expect((await revoke()).error).toBe("<html></html>");
  });

  it("leaves a success with no body a success", async () => {
    answers(() => new Response(null, { status: 204 }));

    expect((await revoke()).error).toBeUndefined();
  });
});

// What the chrome learns from a request while it is still open.
//
// The failure this covers is entirely invisible: the count is read by the rail,
// so a route that stopped being counted looks like an agent that did nothing,
// which is exactly what the surface would report if the agent HAD done nothing.
describe("the api client's model-call count", () => {
  it("counts a route whose handler calls a model and waits", async () => {
    const seen: number[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        seen.push(modelCallsInFlight());
        return new Response(JSON.stringify({}), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    await api.POST("/contacts/{id}/draft-email", {
      params: { path: { id: "01a0-4cd2" } },
      body: {},
    });

    expect(seen).toEqual([1]);
    expect(modelCallsInFlight()).toBe(0);
  });

  // The draft is not the only route a contact presses and then waits on. This
  // one is here because the list read three routes while the contract had
  // nine, and a route missing from it fails the only way that cannot be seen:
  // the chrome reports an agent at rest, which is exactly what it would report
  // if the agent were.
  it("counts a model route that is not the draft", async () => {
    const seen: number[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        seen.push(modelCallsInFlight());
        return new Response(JSON.stringify({}), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    await api.POST("/knowledge/corpora/{id}/ask", {
      params: { path: { id: "01a0-4cd2" } },
      body: { question: "what did we promise them" },
    });

    expect(seen).toEqual([1]);
    expect(modelCallsInFlight()).toBe(0);
  });

  // A refused draft is the agent no longer working just as surely as a
  // delivered one. Counted down on every ending, or the orb would stay lit for
  // the rest of the session on one 422.
  it("stops counting a model route that was refused", async () => {
    // Seen rising as well as settling: a route that was never counted also
    // ends at zero, and that is the invisible failure this file exists for.
    const seen: number[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        seen.push(modelCallsInFlight());
        return new Response(JSON.stringify({ code: "validation_error" }), {
          status: 422,
          headers: { "Content-Type": "application/problem+json" },
        });
      }),
    );

    await api.POST("/contacts/{id}/draft-email", {
      params: { path: { id: "01a0-4cd2" } },
      body: {},
    });

    expect(seen).toEqual([1]);
    expect(modelCallsInFlight()).toBe(0);
  });

  // The meeting brief is assembled fresh on every open — nothing is stored, so
  // every GET is two model calls — and it is a READ. The count used to admit
  // POST only, so a contact opened the brief, waited on the agent for the whole
  // of it, and the chrome reported an agent at rest: the failure this file
  // exists for, arriving through the verb rather than the path.
  it("counts a read whose handler generates on every call", async () => {
    const seen: number[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        seen.push(modelCallsInFlight());
        return new Response(JSON.stringify({}), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    await api.GET("/activities/{id}/meeting-brief", {
      params: { path: { id: "01a0-4cd2" } },
    });

    expect(seen).toEqual([1]);
    expect(modelCallsInFlight()).toBe(0);
  });

  // The dossier and the growth-fit reading are READ at the same paths they are
  // asked for, and served from the store when a reading exists. A panel loading
  // the last reading is the reader's own click, and counting it lit the orb for
  // a fetch the agent had nothing to do with — so a stored answer, which is
  // back inside the grace, is never counted.
  it("does not count a stored reading", async () => {
    const seen: number[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        seen.push(modelCallsInFlight());
        return new Response(JSON.stringify({}), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    await api.GET("/companies/{id}/dossier", {
      params: { path: { id: "01a0-4cd2" } },
    });

    expect(seen).toEqual([0]);
    expect(modelCallsInFlight()).toBe(0);
  });

  // The same read with no reading stored is a generation the contact waits on,
  // and the only thing that tells the two apart from here is time: a stored
  // answer is back in a few hundred milliseconds, a model's in many seconds. So
  // the count begins once the request has outlived a stored answer, and ends
  // with the request like any other.
  it("counts a cache-backed read once it has outlived a stored answer", async () => {
    vi.useFakeTimers();
    let answer: (response: Response) => void = () => {
      throw new Error("the fetch was not opened");
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(
        () =>
          new Promise<Response>((resolve) => {
            answer = resolve;
          }),
      ),
    );

    const pending = api.GET("/companies/{id}/dossier", {
      params: { path: { id: "01a0-4cd2" } },
    });
    expect(modelCallsInFlight()).toBe(0);

    await vi.advanceTimersByTimeAsync(CACHE_ANSWER_GRACE_MS);
    expect(modelCallsInFlight()).toBe(1);

    answer(
      new Response(JSON.stringify({}), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      }),
    );
    await pending;
    expect(modelCallsInFlight()).toBe(0);
  });

  // An ordinary read is the reader's own click, not the agent's work. The rail
  // once derived the agent's state from the browser's fetches, and the result
  // was a Core that reported a list loading in the agent's own vocabulary.
  it("does not count an ordinary read", async () => {
    const seen: number[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        seen.push(modelCallsInFlight());
        return new Response(JSON.stringify({}), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );

    await api.GET("/me");

    expect(seen).toEqual([0]);
  });
});

it("shows model work when Analytics interpretation outlives a cached answer", async () => {
  vi.useFakeTimers();
  let settle: ((reply: Response) => void) | undefined;
  vi.stubGlobal(
    "fetch",
    vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          settle = resolve;
        }),
    ),
  );
  const pending = api.POST("/analytics/assessment", {
    body: {
      selection: {
        scope: { kind: "workspace" },
        period: "this_quarter",
        target_basis: "fiscal_quarter",
        close_window: "all_open",
        metrics: [],
        blocks: [],
      },
    },
  });
  await vi.advanceTimersByTimeAsync(CACHE_ANSWER_GRACE_MS + 1);
  expect(modelCallsInFlight()).toBe(1);
  if (!settle) throw new Error("assessment request did not open");
  settle(
    new Response("{}", { headers: { "Content-Type": "application/json" } }),
  );
  await pending;
  expect(modelCallsInFlight()).toBe(0);
});
