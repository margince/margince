// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { vi } from "vitest";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { ScheduledSendsScreen } from "../features/mail/scheduledsends";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { problemResponse } from "./compose.testkit";
import {
  checksAnswer,
  historyAnswer,
  listAnswer,
  type PreviewFor,
} from "./scheduledsends.answers";
import { allowedPreview } from "./sendpermission.testkit";

export type Send = {
  id: string;
  status: "scheduled" | "released" | "sent" | "cancelled" | "held";
  scheduled_at: string;
  scheduled_tz: string;
  scheduled_intent?: { wall_clock: string; timezone: string };
  subject: string;
  to: string[];
  version: number;
  created_at: string;
  updated_at: string;
  held_reason?: string;
  anchor_activity_id?: string;
  review_id?: string;
  review_actions?: string[];
  delivery_status?: string;
  delivery_outcome?: string;
  delivery_reason_code?: string;
  can_send_again?: boolean;
  sent_at?: string;
  activity_id?: string;
  cc?: string[];
  bcc?: string[];
  timed?: boolean;
  recipient_contacts?: {
    address: string;
    contact: { id: string; name: string; company_name?: string };
  }[];
  recipient_countries?: { address: string; country: string | null }[];
  channel_provider?: string;
};

// The reader's own zone, whatever machine this runs on. A zone assertion then
// proves "the zone is named when it is not yours" on any laptop.
export const readerZone = browserZone();

export const WAITING: Send = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: readerZone,
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

/** One of several waiting messages, each with its own id, subject and version. */
export function waiting(index: number, overrides: Partial<Send> = {}): Send {
  return {
    ...WAITING,
    id: `019f7e65-fbf7-7114-b114-40af4af64${String(index).padStart(3, "0")}`,
    subject: `Quote ${index}`,
    scheduled_at: new Date(Date.UTC(2026, 8, 1, 7, index)).toISOString(),
    version: 10 + index,
    ...overrides,
  };
}

/** Every request the screen made, so a test can assert on the write itself. */
export type Call = {
  method: string;
  path: string;
  query: URLSearchParams;
  body: unknown;
  ifMatch: string | null;
};

function json(value: unknown): Response {
  return new Response(JSON.stringify(value), {
    headers: { "Content-Type": "application/json" },
  });
}

async function readCall(
  input: RequestInfo | URL,
  init?: RequestInit,
): Promise<Call> {
  const request = input instanceof Request ? input : null;
  const url = new URL(request ? request.url : String(input), "https://test");
  const headers = new Headers(init?.headers ?? request?.headers);
  // The client hands `fetch` a Request for a write, so the body is on the
  // Request rather than on `init`. Read both, or a write's payload reads as
  // absent and a test asserting on it passes for the wrong reason.
  let raw = "";
  if (init?.body) raw = String(init.body);
  else if (request) raw = await request.clone().text();
  return {
    method: init?.method ?? request?.method ?? "GET",
    path: url.pathname,
    query: url.searchParams,
    body: raw === "" ? null : JSON.parse(raw),
    ifMatch: headers.get("If-Match"),
  };
}

type Route = (call: Call) => Response | Promise<Response>;

/** How a PATCH that got no usable answer reaches the client. */
export const LOST_ANSWERS = {
  "a dropped connection": () =>
    Promise.reject(new TypeError("Failed to fetch")),
  "a gateway's 504 page": () =>
    new Response("<html><h1>504 Gateway Time-out</h1></html>", {
      status: 504,
      headers: { "Content-Type": "text/html" },
    }),
  "a gateway's empty 504": () =>
    new Response(null, { status: 504, headers: { "Content-Length": "0" } }),
  "an empty 200": () => new Response(null, { status: 200 }),
} as const;

/** Answers one PATCH; calling `commit` first is the server keeping the move. */
export type MoveAnswer = (commit: () => Send) => Response | Promise<Response>;

const refusal = (status: number, code: string) =>
  problemResponse(
    { type: "about:blank", title: "Refused", status, code },
    status,
  );

export const refused: MoveAnswer = () => refusal(422, "mailbox_not_connected");

/**
 * PATCH routes of a server that keeps each move in `rows` and refuses a stale
 * If-Match. `answers` takes the first writes to a message, by its id, in turn.
 */
export function keepingMoves(
  rows: Send[],
  answers: Readonly<Record<string, readonly MoveAnswer[]>> = {},
): Record<string, Route> {
  const taken = new Map<string, number>();
  return Object.fromEntries(
    rows.map(({ id }, index) => [
      `PATCH /scheduled-sends/${id}`,
      ({ body, ifMatch }: Call) => {
        const commit = () => {
          const row = rows[index];
          if (!row) throw new Error(`no row ${id}`);
          const kept = {
            ...row,
            ...(typeof body === "object" ? body : {}),
            status: "scheduled" as const,
            version: row.version + 1,
          };
          rows[index] = kept;
          return kept;
        };
        const turn = taken.get(id) ?? 0;
        taken.set(id, turn + 1);
        const answer = answers[id]?.[turn];
        if (answer) return answer(commit);
        return ifMatch === String(rows[index]?.version)
          ? json(commit())
          : refusal(409, "version_skew");
      },
    ]),
  );
}

export function mountQueue(
  rows: Send[],
  preview: PreviewFor = allowedPreview,
  mailboxes: readonly unknown[] = [],
  routes: Readonly<Record<string, Route>> = {},
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  const calls: Call[] = [];
  const answer = (call: Call): Response | Promise<Response> => {
    const { method, path, query } = call;
    const route = routes[`${method} ${path.replace(/^\/v1/, "")}`];
    if (route) return route(call);
    if (path.endsWith("/cancel")) return new Response(null, { status: 204 });
    if (method === "PATCH") {
      const moved = rows.find((row) => path.endsWith(row.id));
      return json({ ...moved, version: (moved?.version ?? 0) + 1 });
    }
    if (path.endsWith("/connectors")) return json({ data: mailboxes });
    if (path.endsWith("/history")) return json(historyAnswer(rows, query));
    if (path.endsWith("/send-checks")) return json(checksAnswer(rows, preview));
    return json(listAnswer(rows, query));
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const call = await readCall(input, init);
      calls.push(call);
      return answer(call);
    }),
  );
  const page = (open: boolean) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {open && <ScheduledSendsScreen />}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(page(true));
  /** Leaves the page, or opens it again over the same cache. */
  const setOpen = (open: boolean) => rerender(page(open));
  return { calls, setOpen };
}

export const LATER = "2026-09-04T07:00:00Z";

/** A queue whose next read holds what each answered write left behind. */
export function mountMoving(start: readonly Send[]) {
  let rows = [...start];
  const answers: Array<() => void> = [];
  const routes = Object.fromEntries(
    start.map((send) => [
      `PATCH /scheduled-sends/${send.id}`,
      () =>
        new Promise<Response>((resolve) => {
          const there = rows.some(
            (row) => row.id === send.id && row.scheduled_at === LATER,
          );
          answers.push(() => {
            const moved: Send = {
              ...send,
              status: "scheduled",
              scheduled_at: there ? send.scheduled_at : LATER,
              version: send.version + answers.length,
            };
            rows = rows.map((row) => (row.id === send.id ? moved : row));
            resolve(Response.json(moved));
          });
        }),
    ]),
  );
  const { calls, setOpen } = mountQueue([...start], undefined, [], {
    ...routes,
    "GET /scheduled-sends": ({ query }) =>
      Response.json(listAnswer(rows, query)),
    "GET /scheduled-sends/send-checks": () => Response.json(checksAnswer(rows)),
  });
  return { answers, calls, setOpen };
}

/** A 409 whose problem body carries the skew code, on the write named. */
export function mountRefusing(rows: Send[], refuse: "PATCH" | "POST") {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test",
      );
      const method = init?.method ?? request?.method ?? "GET";
      if (method === refuse) {
        return new Response(
          JSON.stringify({
            type: "about:blank",
            title: "Conflict",
            status: 409,
            code: "version_skew",
            detail: "row version 3 is not the current version",
          }),
          {
            status: 409,
            headers: { "Content-Type": "application/problem+json" },
          },
        );
      }
      if (url.pathname.endsWith("/scheduled-sends")) {
        return new Response(JSON.stringify(rows), {
          headers: { "Content-Type": "application/json" },
        });
      }
      if (url.pathname.endsWith("/send-checks")) {
        return new Response(JSON.stringify(checksAnswer(rows)), {
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response(null, { status: 204 });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ScheduledSendsScreen />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

/** The open Reschedule panel of one message, so a query proves whose picker it drives. */
export function picker(subject = WAITING.subject) {
  return within(
    screen.getByRole("dialog", { name: `${en["sched.move"]}: ${subject}` }),
  );
}
