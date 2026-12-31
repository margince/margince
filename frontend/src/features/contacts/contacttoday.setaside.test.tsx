// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { useContact360 } from "../../lib/contact360";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { ContactFocusCard } from "./contactfocus";

// The contact page's moment can be set aside in place, and the Undo brings it
// back. The page re-reads after each, so the row leaves and returns because
// the server says so.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Contact360 = components["schemas"]["Contact360"];
type ContactMoment = components["schemas"]["ContactMoment"];

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-08-10T09:00:00Z",
  updated_at: "2026-08-10T09:00:00Z",
} as const;

const MOMENT: ContactMoment = {
  claim_key: "moment:gone_quiet",
  evidence_fingerprint: "fp-quiet",
  rule: "gone_quiet",
  headline: "Dana has gone quiet",
  why_now: "Your last message went out 40 days ago.",
  confidence: "observed_fact",
  evidence: [],
  recommended_action: {
    kind: "draft_reply",
    label: "Write to Dana",
    state: "available",
  },
};

function view(moment?: ContactMoment): Contact360 {
  return {
    as_of: "2026-08-13T09:00:00Z",
    contact: {
      id: "p-1",
      full_name: "Dana Buyer",
      writable: true,
      ...CAPTURED,
    },
    sections_omitted: [],
    next_steps: { data: [], page: { has_more: false } },
    moment,
  };
}

function Page() {
  const read = useContact360("p-1");
  if (!read.data) return null;
  return (
    <ContactFocusCard
      view={read.data}
      onOpenTab={() => {}}
      onAction={() => {}}
    />
  );
}

it("sets the moment aside, and the Undo puts it back", async () => {
  let setAside = false;
  const sent: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "create"],
      contact: ["read", "update"],
    }),
    "GET /contacts/p-1/360": () =>
      jsonResponse(view(setAside ? undefined : MOMENT)),
    "POST /contacts/p-1/moment/dismiss": (body) => {
      sent.push(body);
      setAside = true;
      return new Response(null, { status: 204 });
    },
    "DELETE /contacts/p-1/moment/dismiss": () => {
      setAside = false;
      return new Response(null, { status: 204 });
    },
  });
  // The route table drops the query string, so the Undo's URL is caught here.
  const routed = globalThis.fetch;
  const undoUrls: string[] = [];
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : null;
    if ((request?.method ?? init?.method) === "DELETE") {
      undoUrls.push(request ? request.url : String(input));
    }
    return routed(input, init);
  });
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ToastProvider>
          <Page />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const user = userEvent.setup();

  await screen.findByText(MOMENT.headline);
  await user.click(
    screen.getByRole("button", {
      name: en["worklist.disposition.verb.notNow"],
    }),
  );

  await waitFor(() => expect(screen.queryByText(MOMENT.headline)).toBeNull());
  expect(sent).toEqual([
    { claim_key: MOMENT.claim_key, evidence_fingerprint: "fp-quiet" },
  ]);
  await user.click(
    await screen.findByRole("button", { name: en["common.undo"] }),
  );

  await screen.findByText(MOMENT.headline);
  // The Undo names the evidence it undoes, so an old toast cannot clear a
  // newer dismissal of changed evidence.
  const undo = new URL(undoUrls[0] ?? "", "https://margince.test");
  expect(undo.searchParams.get("claim_key")).toBe(MOMENT.claim_key);
  expect(undo.searchParams.get("evidence_fingerprint")).toBe("fp-quiet");
});

// Its headline says the rule's name again, so the card states the reason.
const WAITING: ContactMoment = {
  ...MOMENT,
  claim_key: "moment:awaiting_reply",
  rule: "awaiting_reply",
  headline: "Waiting for their reply",
  done: { activity_id: "a-sent" },
};

function renderPage() {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ToastProvider>
          <Page />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("marks our message done, and the Undo picks it back up", async () => {
  let handled = false;
  const sent: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "create"],
      contact: ["read", "update"],
    }),
    "GET /contacts/p-1/360": () =>
      jsonResponse(view(handled ? undefined : WAITING)),
    "PUT /activities/a-sent/disposition": (body) => {
      sent.push(body);
      handled = true;
      return new Response(null, { status: 204 });
    },
    "DELETE /activities/a-sent/disposition": () => {
      handled = false;
      return new Response(null, { status: 204 });
    },
  });
  const routed = globalThis.fetch;
  const undoUrls: string[] = [];
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : null;
    if ((request?.method ?? init?.method) === "DELETE") {
      undoUrls.push(request ? request.url : String(input));
    }
    return routed(input, init);
  });
  renderPage();
  const user = userEvent.setup();

  await screen.findByText(WAITING.why_now);
  await user.click(
    screen.getByRole("button", {
      name: en["worklist.disposition.verb.handled"],
    }),
  );

  await waitFor(() => expect(screen.queryByText(WAITING.why_now)).toBeNull());
  expect(sent).toEqual([{ disposition: "handled" }]);
  await screen.findByText(en["contact.moment.doneToast"]);
  await user.click(
    await screen.findByRole("button", { name: en["common.undo"] }),
  );

  await screen.findByText(WAITING.why_now);
  const undo = new URL(undoUrls[0] ?? "", "https://margince.test");
  expect(undo.pathname).toMatch(/\/activities\/a-sent\/disposition$/);
  expect(undo.searchParams.get("scope")).toBe("mine");
});

it("offers no Done where the server named nothing a press would change", async () => {
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "create"],
      contact: ["read", "update"],
    }),
    "GET /contacts/p-1/360": () =>
      jsonResponse(view({ ...WAITING, done: undefined })),
  });
  renderPage();

  await screen.findByText(WAITING.why_now);
  expect(
    screen.queryByRole("button", {
      name: en["worklist.disposition.verb.handled"],
    }),
  ).toBeNull();
  expect(
    screen.getByRole("button", {
      name: en["worklist.disposition.verb.notNow"],
    }),
  ).not.toBeNull();
});

it("names the set-aside for a reader who may not change the contact", async () => {
  const theirs = view(MOMENT);
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read", "create"],
      contact: ["read", "update"],
    }),
    "GET /contacts/p-1/360": () =>
      jsonResponse({
        ...theirs,
        contact: { ...theirs.contact, writable: false },
      }),
  });
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <ToastProvider>
          <Page />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );

  expect(
    await screen.findByRole("button", { name: en["record.setAside.forMe"] }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: en["record.setAside.verb"] }),
  ).toBeNull();
});
