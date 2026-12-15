/** @vitest-environment happy-dom */
import { QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createQueryClient } from "../app/queryclient";
import { useCompany360 } from "../features/companies/company360";
import { useContact360 } from "../features/contacts/contact360";
import { useDealStatusCard } from "../features/deals/dealstatus.queries";
import { useOutcomeReviews } from "../features/deals/outcomereview.queries";
import {
  useProject360,
  useProjectScreenReads,
} from "../features/projects/project360.reads";
import { useDeal } from "../lib/dealread";

// A RECORD RE-READS ITSELF WHILE SOMEBODY IS LOOKING AT IT (FE-PARAM-5).
//
// The failure this covers is silent by construction: a page read once on
// arrival keeps answering from that instant, and a stale "what needs you"
// looks exactly like a current one — so nothing on screen says the task an
// agent filed two minutes ago is missing. Only a second read proves the
// cadence, and only a stopped clock proves the tab nobody is looking at is
// not polling all night.
//
// Driven through each record page's OWN read against the app's own client,
// rather than asserting the policy's predicate: what could actually go wrong
// is a page reading under a key the policy does not recognise, and a test of
// the predicate alone would agree with itself and pass straight through that.

// FE-PARAM-5's cadence, mirrored here so a case can advance past exactly one
// of them rather than a bare number that could mean anything.
const LIVE_RECORD_MS = 60_000;

function jsonResponse(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}

// THE APP'S OWN CLIENT. The cadence is a default of that client keyed on the
// read, so a bare QueryClient built here would prove a policy nothing ships.
let client: ReturnType<typeof createQueryClient>;

// What the tab reports, read by the library's focus manager through the
// `visibilitychange` event — which is what v5 listens on, not `focus`.
let visibility: DocumentVisibilityState = "visible";

function wrapper({ children }: Readonly<{ children: ReactNode }>) {
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

/**
 * Mounts one record read against a counted fetch stub.
 *
 * `body` because a read that unwraps an envelope needs one to unwrap: a bare
 * `{}` leaves its hook returning undefined, which react-query treats as a
 * failed query and retries — counting reads this test would read as a cadence.
 */
function mount(read: () => unknown, body: unknown = {}) {
  const paths: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      paths.push(new URL(request.url).pathname);
      return jsonResponse(body);
    }),
  );
  const { unmount } = renderHook(read, { wrapper });
  return { unmount, paths };
}

/** Lets every timer up to `ms` fire, and every promise they start settle. */
async function advance(ms: number): Promise<void> {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

beforeEach(() => {
  client = createQueryClient();
  visibility = "visible";
  Object.defineProperty(document, "visibilityState", {
    configurable: true,
    get: () => visibility,
  });
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(document, "visibilityState");
});

/**
 * Leaves the tab and comes back, `away` apart.
 *
 * Dispatched on WINDOW: v5's focus manager listens there, and the real
 * `visibilitychange` reaches it by bubbling up from the document. A synthetic
 * one dispatched on the document does not bubble, so it arrives nowhere — and
 * a case built on it reads exactly like a refetch that did not happen.
 */
async function leaveAndReturn(away: number): Promise<void> {
  visibility = "hidden";
  await act(async () => {
    window.dispatchEvent(new Event("visibilitychange"));
  });
  await advance(away);
  visibility = "visible";
  await act(async () => {
    window.dispatchEvent(new Event("visibilitychange"));
  });
  await advance(0);
}

describe("a record the reader has open", () => {
  // One case per composite read, and each names the record kind rather than
  // sharing a loop: a page that drops the options fails by name here.
  const reads: ReadonlyArray<[string, () => unknown, string]> = [
    ["a contact", () => useContact360("p-1"), "/v1/contacts/p-1/360"],
    ["an account", () => useCompany360("o-1"), "/v1/companies/o-1/360"],
    ["a project", () => useProject360("pr-1"), "/v1/projects/pr-1/360"],
    ["a deal", () => useDeal("d-1"), "/v1/deals/d-1"],
  ];

  for (const [kind, read, path] of reads) {
    it(`re-reads ${kind} while it is on screen`, async () => {
      const { paths } = mount(read);
      await advance(0);
      expect(paths).toEqual([path]);

      await advance(LIVE_RECORD_MS);
      expect(paths).toEqual([path, path]);
    });
  }

  it("re-reads the deal's obligations while its cached prose stays server governed", async () => {
    const { paths } = mount(() => useDealStatusCard("d-1", true));
    await advance(0);
    await advance(LIVE_RECORD_MS);
    expect(paths).toEqual(["/v1/deals/d-1/status", "/v1/deals/d-1/status"]);
  });

  it("re-reads the deal's outcome reviews, which are read against the deal", async () => {
    // Not a record of its own: this list is read AGAINST the deal record, each
    // review captioned as this closing's or an earlier one by comparing it with
    // the deal's closing_occurrence_id. The deal re-reads itself every minute,
    // so this has to as well — otherwise the deal advances to a closing a
    // colleague has already reviewed and the panel goes on inviting a review
    // nobody needs, for as long as the tab stays open.
    const { paths } = mount(() => useOutcomeReviews("d-1", true), { data: [] });
    await advance(0);
    await advance(LIVE_RECORD_MS);
    expect(paths).toEqual([
      "/v1/deals/d-1/outcome-reviews",
      "/v1/deals/d-1/outcome-reviews",
    ]);
  });

  // The 360 refuses an archived project, so its row is what learns of a restore.
  it("re-reads an archived project's row, and a live one's 360 alone", async () => {
    const paths: string[] = [];
    let archived = true;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname;
        paths.push(path);
        if (path.endsWith("/360") && archived) {
          return new Response(JSON.stringify({ status: 404 }), {
            status: 404,
            headers: { "Content-Type": "application/problem+json" },
          });
        }
        return jsonResponse({
          id: "pr-1",
          archived_at: archived ? "2026-11-01T09:00:00Z" : null,
        });
      }),
    );
    renderHook(() => useProjectScreenReads("pr-1"), { wrapper });
    await advance(0);
    expect(paths).toEqual(["/v1/projects/pr-1/360", "/v1/projects/pr-1"]);

    // Restored elsewhere: the row's next read turns the 360 back on.
    archived = false;
    await advance(LIVE_RECORD_MS + 1_000);
    expect(paths.slice(2)).toEqual([
      "/v1/projects/pr-1",
      "/v1/projects/pr-1/360",
    ]);

    await advance(LIVE_RECORD_MS);
    expect(paths.slice(4)).toEqual(["/v1/projects/pr-1/360"]);
  });

  it("opens a live project on its 360 and never reads its row", async () => {
    const { paths } = mount(() => useProjectScreenReads("pr-1"), {
      id: "pr-1",
    });
    await advance(0);
    await advance(LIVE_RECORD_MS);
    expect(paths).toEqual(["/v1/projects/pr-1/360", "/v1/projects/pr-1/360"]);
  });

  // The return is what the minute-long cadence is priced against, so it has
  // to actually read. `refetchOnWindowFocus: true` would not: it refetches on
  // return only when the read is already stale, so a reader back inside
  // FE-PARAM-1's thirty seconds is served the cache and waits out the
  // interval — the one case the cadence was made slower on the strength of.
  it("re-reads on the way back in, inside the stale window", async () => {
    const { paths } = mount(() => useContact360("p-1"));
    await advance(0);

    await leaveAndReturn(5_000);
    expect(paths).toHaveLength(2);
  });

  it("stops re-reading once the reader has closed it", async () => {
    // The interval belongs to the mounted query. A page left behind that went
    // on asking would be every record a rep opened all day, forever.
    const { unmount, paths } = mount(() => useContact360("p-1"));
    await advance(0);
    unmount();

    await advance(LIVE_RECORD_MS * 3);
    expect(paths).toHaveLength(1);
  });
});
