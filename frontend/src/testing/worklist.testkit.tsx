// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/**
 * The harness the Worklist's test files share.
 *
 * Extracted when `worklist.test.tsx` crossed the 1000-line ceiling and had to
 * split. The alternative was copying `day`, `row` and `stub` into the second
 * file, and two copies of a fixture builder drift: one gains a field the
 * contract added, the other keeps describing a row the server no longer sends,
 * and the tests disagree about what a queue looks like.
 *
 * A `.tsx` module rather than a `.test.tsx` one, so vitest does not collect it
 * as a suite of its own with no cases in it.
 */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  type RenderResult,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { vi } from "vitest";
import type { components } from "../api/schema";
import { ChannelReplyHost } from "../app/channelreplyhost";
import { WorklistScreen } from "../features/worklist/worklist";
import { type Locale, LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { WORKLIST_VIEWS } from "../lib/worklistviews";

export { row } from "../features/worklist/worklist.fixtures";

export type Worklist = components["schemas"]["Worklist"];
export type WorklistItem = components["schemas"]["WorklistItem"];

export function jsonResponse(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "content-type": "application/json" },
  });
}

function withoutQuery(url: string): string {
  const [path = ""] = url.split("?");
  return path;
}

// The DAY's own read, told apart from its siblings under the same prefix.
//
// `/worklist/hidden` and `/worklist/team` both start with `/worklist`, so a
// prefix match answered them with the queue body. A Worklist has no `members`,
// and the team board threw reading it — a throw that failed no test, because it
// lands in React's render rather than in an assertion. The suite passed and
// printed an unhandled error nobody owned.
function isWorklistRead(url: string): boolean {
  return withoutQuery(url).endsWith("/worklist");
}

// The quietest board the server can actually send.
//
// NOT an empty `members`: the contract says the array is never empty, because a
// caller on no team is their own single row — "only you" and "nobody" are
// different answers and the second reads as an outage. A fixture holding zero
// members would model a response production does not produce.
const QUIET_BOARD = {
  as_of: "2026-08-31T09:00:00Z",
  members: [
    {
      user_id: "00000000-0000-7000-8000-000000000001",
      display_name: "The reader",
      counts: { waiting: 0, at_risk: 0, overdue: 0 },
    },
  ],
  unassigned: { waiting: 0, at_risk: 0, overdue: 0 },
  truncated: false,
};

// The board's own read, so it is answered with a board rather than the
// catch-all. A test that wants rows on it stubs fetch itself.
function isTeamBoardRead(url: string): boolean {
  return withoutQuery(url).endsWith("/worklist/team");
}

// The reads `stub`'s one optional answer is served to.
const ANSWERED_READS = [
  /\/automations\/runs\/[^/]+\/retry$/,
  /\/approvals\/[^/]+$/,
  /\/deal-suggestions$/,
];

/**
 * The page as a server that knows views answers it: the asked view echoed. A
 * fixture that names its own view keeps it.
 */
export function echoView(
  url: string,
  page: Worklist | undefined,
): Worklist | undefined {
  const asked = new URL(url, "http://localhost").searchParams.get("view");
  const view = WORKLIST_VIEWS.find((known) => known === asked);
  return page && view && page.view === undefined ? { ...page, view } : page;
}

/**
 * The queue, plus the one approval a decision row fetches whole. A row sends a
 * sentence; deciding needs the payload, the stager and the evidence, so the row
 * being decided reads the approval it is showing.
 */
export function stub(day: Worklist, answer?: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (isWorklistRead(url)) {
        return jsonResponse(echoView(url, day));
      }
      // One optional answer, served to whichever of the single-record
      // endpoints a test drives (or to the suggestions a suggestion row
      // reads). They cannot all be in play in one test: an approval read and a
      // retry write sit on different rows.
      if (
        answer &&
        ANSWERED_READS.some((path) => path.test(withoutQuery(url)))
      ) {
        return jsonResponse(answer);
      }
      if (isTeamBoardRead(url)) {
        return jsonResponse(QUIET_BOARD);
      }
      // A conversation pane reads the message; this stub has none to give.
      if (withoutQuery(url).endsWith("/email-presentation")) {
        return new Response(JSON.stringify({ code: "service_unavailable" }), {
          status: 503,
          headers: { "Content-Type": "application/problem+json" },
        });
      }
      // A task write answers the row it produced, version and all. The verbs
      // chain — a completion is undone by a second write — and the second one
      // pins on what the first returned, so a stub answering an empty envelope
      // would make the undo refuse itself.
      if (/\/activities\/[^/?]+$/.test(withoutQuery(url))) {
        return jsonResponse({ version: 4 });
      }
      return jsonResponse({ data: [] });
    }),
  );
}

/**
 * A walk: one response per page, served in order, keyed by the cursor.
 *
 * The queue pages with a `cursor`, and a stub that answers the same body to
 * every request would let a "load more" test pass while loading the same rows
 * again. This serves page N+1 only when the request carries page N's cursor,
 * so a client that drops the cursor gets page one forever and the test fails.
 */
export function stubWalk(pages: readonly Worklist[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (isTeamBoardRead(url)) {
        return jsonResponse(QUIET_BOARD);
      }
      if (!isWorklistRead(url)) {
        return jsonResponse({ data: [] });
      }
      const cursor = new URL(url, "http://localhost").searchParams.get(
        "cursor",
      );
      if (!cursor) {
        return jsonResponse(echoView(url, pages[0]));
      }
      const at = pages.findIndex((page) => page.next_cursor === cursor);
      return jsonResponse(echoView(url, at >= 0 ? pages[at + 1] : pages[0]));
    }),
  );
}

/**
 * The panel a heading belongs to. Panel draws a bare <section> with no
 * accessible name, so the heading is the only handle a test has on it.
 */
export function panelNamed(heading: HTMLElement): HTMLElement {
  const panel = heading.closest("section");
  if (!panel) {
    throw new Error(`no panel around the heading "${heading.textContent}"`);
  }
  return panel;
}

/** The name of a row's menu, which names the row it belongs to. */
export function rowMenuName(title: string): string {
  return en["worklist.rowMenu"].replace("{title}", title);
}

/**
 * The menu of the one row on screen, by the start of its name: the rest is the
 * row's title as the row composes it.
 */
export function findRowMenu(): Promise<HTMLElement> {
  const menu = en["worklist.rowMenu"];
  const lead = menu.slice(0, menu.indexOf("{title}"));
  return screen.findByRole("button", {
    name: (name) => name.startsWith(lead),
  });
}

/**
 * A composer verb once it takes a press. Until the host's lazy composer has
 * resolved, it draws a waiting stand-in under the same name, and the stand-in
 * refuses the press. The first composer test in a process meets the stand-in.
 */
export function findPressableVerb(
  name: string,
  scope: Pick<typeof screen, "getByRole"> = screen,
): Promise<HTMLElement> {
  return waitFor(() => {
    const verb = scope.getByRole("button", { name });
    if (verb.getAttribute("aria-disabled") === "true") {
      throw new Error(`"${name}" is still the composer's waiting stand-in`);
    }
    return verb;
  });
}

// The reply dialog loads the composer, then its window, on first use. Loading both while the file is
// collected keeps their cold load out of the first test's waits.
await (await import("../features/mail/compose")).loadComposeWindow();

export function renderWorklist(
  locale: Locale = "en",
  opensOn?: string,
): RenderResult {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>
        <ChannelReplyHost>
          <WorklistScreen opensOn={opensOn} />
        </ChannelReplyHost>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

export function day(over: Partial<Worklist> = {}): Worklist {
  return {
    as_of: "2026-08-31T09:00:00Z",
    scope: "mine",
    scope_options: ["mine"],
    queue: [],
    summary: { urgent: 0, due: 0, lower_priority: 0, total: 0 },
    sources_unavailable: [],
    reach: [],
    counts: [],
    readings: {
      changed_since_brief: 0,
      revenue_at_risk_minor: null,
      buyer_replies: 0,
      prospecting: 0,
      review: 0,
      more_available: false,
    },
    ...over,
  };
}
