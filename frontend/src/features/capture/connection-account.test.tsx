/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { accountsOf } from "../../format/connectorprovider";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import type {
  ConnectAccountInput,
  ImportWindow,
} from "../../lib/connect-account";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { locationDouble } from "../../testing/locationdouble";
import { ConnectionAccountRow } from "./connection-account";
import { type PendingStop, StopConfirm } from "./connection-stop";

// One account on Connections: its services each say how they are doing and
// carry their own verb. The verbs about the whole account sit in its menu.

type CaptureConnection = components["schemas"]["CaptureConnection"];
type BackfillStatus = components["schemas"]["BackfillStatus"];

const gmail: CaptureConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000c1",
  provider: "gmail",
  can_backfill: true,
  status: "connected",
  account_label: "lars@example.de",
  scopes: [
    "https://www.googleapis.com/auth/gmail.readonly",
    "https://www.googleapis.com/auth/gmail.send",
  ],
  last_synced_at: "2026-07-23T09:30:00Z",
  last_success_at: "2026-07-23T09:30:00Z",
  backfill: { state: "done", window: "6m" },
};

const gcal: CaptureConnection = {
  ...gmail,
  id: "018f3a1b-0000-7000-8000-0000000000ca",
  provider: "gcal",
  can_backfill: false,
  scopes: ["https://www.googleapis.com/auth/calendar.events.owned"],
  backfill: undefined,
};

const gdocs: CaptureConnection = {
  ...gcal,
  id: "018f3a1b-0000-7000-8000-0000000000cd",
  provider: "gdocs",
  scopes: [
    "https://www.googleapis.com/auth/documents.readonly",
    "https://www.googleapis.com/auth/userinfo.email",
  ],
};

const running: BackfillStatus = {
  state: "running",
  window: "6m",
  estimated_messages: 3560,
  counts: {
    messages_scanned: 1240,
    captured: 412,
    contacts_created: 38,
    companies_created: 9,
  },
  updated_at: new Date().toISOString(),
};

type Handler = (request: Request) => Response | Promise<Response>;

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// Routes match on method and the end of the path. Anything unrouted answers an
// empty page, which is what the settings reads beside the row fall back on.
function stubApi(routes: Record<string, Handler> = {}) {
  const calls: Request[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      calls.push(request);
      const path = new URL(request.url).pathname;
      const route = Object.keys(routes).find((key) => {
        const [method, suffix] = key.split(" ");
        return request.method === method && path.endsWith(suffix);
      });
      return route ? routes[route](request) : jsonResponse({ data: [] });
    }),
  );
  return calls;
}

function requestsTo(calls: Request[], suffix: string, method: string) {
  return calls.filter(
    (r) => new URL(r.url).pathname.endsWith(suffix) && r.method === method,
  );
}

function renderAccount(
  connections: CaptureConnection[],
  heldWindow: ImportWindow | null = null,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  const [account] = accountsOf(connections);
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone="Europe/Berlin">
          <ConnectionAccountRow
            account={account}
            heldWindow={heldWindow}
            onImapReconnect={() => undefined}
          />
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

async function chooseAccountVerb(verb: string) {
  await userEvent.click(
    await screen.findByRole("button", { name: "More actions for Google" }),
  );
  await userEvent.click(await screen.findByRole("button", { name: verb }));
}

beforeEach(() => {
  vi.stubGlobal("scrollTo", vi.fn());
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the past email service", () => {
  it("draws a running import against its exact estimate, with Stop", async () => {
    const calls = stubApi({
      "GET /connectors/gmail/backfill": () => jsonResponse(running),
      "DELETE /connectors/gmail/backfill": () =>
        jsonResponse({ ...running, state: "cancelled" }),
    });
    renderAccount([{ ...gmail, backfill: running }, gcal]);
    const service = await screen.findByTestId("connector-gmail-past-email");

    const meter = within(service).getByRole("meter");
    expect(meter).toHaveAttribute("aria-valuenow", "1240");
    expect(meter).toHaveAttribute("aria-valuemax", "3560");
    expect(
      within(service).getByText("1,240 of about 3,560 emails checked"),
    ).toBeInTheDocument();
    // The run's state word sits in a live region, so its change is spoken.
    expect(within(service).getByRole("status").textContent).toBe("Reading");
    expect(within(service).getByText("412")).toBeInTheDocument();
    expect(screen.getByText("Syncing")).toBeInTheDocument();

    await userEvent.click(
      within(service).getByRole("button", { name: "Stop" }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "DELETE")).toHaveLength(1),
    );
  });

  // A stopped run may have settled the unread period, which only the
  // connections roster carries.
  it("reads the connections again once its import stops", async () => {
    let run: BackfillStatus = running;
    stubApi({
      "GET /connectors/gmail/backfill": () => jsonResponse(run),
      "DELETE /connectors/gmail/backfill": () => {
        run = { ...running, state: "cancelled" };
        return jsonResponse(run);
      },
    });
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const invalidated = vi.spyOn(client, "invalidateQueries");
    renderAccount([{ ...gmail, backfill: running }], null, client);
    const service = await screen.findByTestId("connector-gmail-past-email");
    expect(invalidated).not.toHaveBeenCalledWith({ queryKey: ["connectors"] });

    await userEvent
      .setup()
      .click(within(service).getByRole("button", { name: "Stop" }));
    await waitFor(() =>
      expect(invalidated).toHaveBeenCalledWith({ queryKey: ["connectors"] }),
    );
  });

  // Gmail stops counting a large mailbox and answers a floor; a bar against a
  // floor would claim a share of a total nobody knows.
  it("counts without a bar when the estimate is a floor", async () => {
    const floor = { ...running, estimate_is_floor: true };
    stubApi({ "GET /connectors/gmail/backfill": () => jsonResponse(floor) });
    renderAccount([{ ...gmail, backfill: floor }]);
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).queryByRole("meter")).toBeNull();
    expect(
      within(service).getByText("1,240 emails checked"),
    ).toBeInTheDocument();
  });

  it("offers the import without counting it when none was asked for", async () => {
    const calls = stubApi();
    renderAccount([{ ...gmail, backfill: { state: "none" } }]);
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByRole("status")).toHaveTextContent(
      englishCopy["connectors.svc.notImported"],
    );
    expect(requestsTo(calls, "/backfill/preview", "POST")).toHaveLength(0);
  });

  // The connect asked for a year; the server held it above its cap, so the
  // row counts that year and waits for one press.
  it("counts a held window and starts it on one press", async () => {
    const calls = stubApi({
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "12m",
          estimated_messages: 8200,
          computed_at: "2026-07-23T10:00:00Z",
        }),
      "POST /connectors/gmail/backfill": () =>
        jsonResponse({ ...running, state: "queued", window: "12m" }, 202),
      "GET /connectors/gmail/backfill": () =>
        jsonResponse({ ...running, state: "queued", window: "12m" }),
    });
    renderAccount([{ ...gmail, backfill: { state: "none" } }], "12m");
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByText("Past email, 1 year")).toBeInTheDocument();
    expect(
      await within(service).findByText("8,200 emails in that time."),
    ).toBeInTheDocument();
    const [preview] = requestsTo(calls, "/backfill/preview", "POST");
    expect(await preview.clone().json()).toEqual({ window: "12m" });

    await userEvent.click(
      within(service).getByRole("button", {
        name: englishCopy["backfill.startCta"],
      }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST")).toHaveLength(1),
    );
    const [start] = requestsTo(calls, "/backfill", "POST");
    expect(await start.clone().json()).toEqual({ window: "12m" });
    await waitFor(() =>
      expect(within(service).getByRole("status").textContent).toBe(
        englishCopy["connectors.svc.queued"],
      ),
    );
  });

  // A reconnect asked for a wider window than the import that already ran, and
  // the server held it. The finished run must not hide the press it owes.
  it("offers a held window over an import that already finished", async () => {
    const calls = stubApi({
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "12m",
          estimated_messages: 8200,
          computed_at: "2026-07-23T10:00:00Z",
        }),
      "POST /connectors/gmail/backfill": () =>
        jsonResponse({ ...running, state: "queued", window: "12m" }, 202),
    });
    renderAccount([gmail], "12m");
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByText("Past email, 1 year")).toBeInTheDocument();
    expect(
      await within(service).findByText("8,200 emails in that time."),
    ).toBeInTheDocument();
    await userEvent.click(
      within(service).getByRole("button", {
        name: englishCopy["backfill.startCta"],
      }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/backfill", "POST")).toHaveLength(1),
    );
    const [start] = requestsTo(calls, "/backfill", "POST");
    expect(await start.clone().json()).toEqual({ window: "12m" });
  });

  it("stops offering a held window once a run of it has finished", async () => {
    const calls = stubApi();
    renderAccount(
      [{ ...gmail, backfill: { state: "done", window: "12m" } }],
      "12m",
    );
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByRole("status").textContent).toBe("Imported");
    expect(
      within(service).queryByRole("button", {
        name: englishCopy["backfill.startCta"],
      }),
    ).toBeNull();
    expect(requestsTo(calls, "/backfill/preview", "POST")).toHaveLength(0);
  });

  it("does not call an import done while mail no sync read is still missing", async () => {
    stubApi();
    renderAccount([
      {
        ...gmail,
        unread_period: {
          from: "2026-06-01T09:00:00Z",
          to: "2026-06-14T09:06:00Z",
          recovering: false,
        },
      },
    ]);
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByRole("status").textContent).toBe(
      englishCopy["connectors.svc.mailMissing"],
    );
    expect(within(service).getByTestId("past-email-unread")).toHaveTextContent(
      "Some mail from 01/06/2026, 11:00 to 14/06/2026, 11:06 may be missing. Import older email with a window that reaches back to 01/06/2026, 11:00.",
    );
  });

  it("says a recovery is reading the unread period, not that mail is missing", async () => {
    stubApi();
    renderAccount([
      {
        ...gmail,
        unread_period: {
          from: "2026-06-01T09:00:00Z",
          to: "2026-06-14T09:06:00Z",
          recovering: true,
        },
      },
    ]);
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByRole("status").textContent).toBe(
      englishCopy["connectors.svc.recovering"],
    );
    expect(within(service).getByTestId("past-email-unread")).toHaveTextContent(
      "Mail from 01/06/2026, 11:00 to 14/06/2026, 11:06 may have been missed and is being read now.",
    );
  });

  it("names the unread period before any import has run", async () => {
    stubApi();
    renderAccount([
      {
        ...gmail,
        backfill: { state: "none" },
        unread_period: {
          from: "2026-06-01T09:00:00Z",
          to: "2026-06-14T09:06:00Z",
          recovering: false,
        },
      },
    ]);
    const service = await screen.findByTestId("connector-gmail-past-email");

    expect(within(service).getByRole("status")).toHaveTextContent(
      englishCopy["connectors.svc.notImported"],
    );
    expect(
      within(service).getByTestId("past-email-unread"),
    ).toBeInTheDocument();
  });

  it("opens the import dialog from the menu, where the scope is counted", async () => {
    const calls = stubApi({
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          estimated_messages: 400,
          computed_at: "2026-07-23T10:00:00Z",
        }),
    });
    renderAccount([{ ...gmail, backfill: { state: "none" } }]);
    await chooseAccountVerb("Import older email");

    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["connectors.menu.importOlder"],
    });
    expect(
      await within(dialog).findByText("400 emails in that time."),
    ).toBeInTheDocument();
    expect(requestsTo(calls, "/backfill/preview", "POST")).toHaveLength(1);
  });

  it("offers the PST import in the menu of an Outlook mailbox only, on its file step", async () => {
    const user = userEvent.setup();
    stubApi();
    renderAccount([{ ...gmail, backfill: { state: "none" } }]);
    await user.click(
      await screen.findByRole("button", { name: "More actions for Google" }),
    );
    expect(
      screen.queryByRole("button", { name: englishCopy["backfill.pstCta"] }),
    ).toBeNull();
    cleanup();
    stubApi();
    renderAccount([
      { ...gmail, provider: "graph", backfill: { state: "none" } },
    ]);
    await user.click(
      await screen.findByRole("button", { name: /More actions for/ }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["backfill.pstCta"],
      }),
    );
    expect(
      await screen.findByLabelText(englishCopy["backfill.pstFileLabel"]),
    ).toBeInTheDocument();
  });
});

describe("each service's health", () => {
  it("marks the broken service once and puts its reconnect on the account", async () => {
    stubApi();
    renderAccount([
      { ...gmail, status: "reauth_required", last_sync_error_class: "auth" },
      gcal,
    ]);
    const newMail = await screen.findByTestId("connector-gmail");
    const calendar = screen.getByTestId("connector-gcal");

    expect(
      within(newMail).getByText(englishCopy["connectors.health.reconnect"]),
    ).toBeInTheDocument();
    expect(within(calendar).getByText("Up to date")).toBeInTheDocument();
    for (const service of [newMail, calendar]) {
      expect(
        within(service).queryByRole("button", { name: "Reconnect" }),
      ).toBeNull();
    }
    const reconnect = screen.getByRole("button", { name: "Reconnect" });
    expect(reconnect).toHaveClass("btn-primary");
    expect(
      screen.getByText(englishCopy["connectors.health.attention"]),
    ).toBeInTheDocument();
    expect(
      screen.getAllByText(/./, { selector: ".provider-row-reason" }),
    ).toHaveLength(1);
  });

  it("offers no reconnect for a failure streak a reconnect would not mend", async () => {
    stubApi();
    renderAccount([{ ...gmail, last_sync_error_class: "rate_limited" }, gcal]);
    await screen.findByTestId("connector-gmail");

    expect(
      screen.getAllByText(englishCopy["connectors.health.attention"]),
    ).toHaveLength(2);
    expect(screen.queryByRole("button", { name: "Reconnect" })).toBeNull();
  });

  it("offers the calendar a mailbox-only account is missing", async () => {
    vi.stubGlobal("location", locationDouble({ assign: vi.fn() }));
    const calls = stubApi({
      "POST /connectors/gcal/connect": () =>
        jsonResponse({ authorize_url: "https://accounts.google/consent" }),
    });
    renderAccount([gmail]);
    const calendar = await screen.findByTestId("connector-calendar-missing");

    await userEvent.click(
      within(calendar).getByRole("button", {
        name: englishCopy["connectors.connectCalendar"],
      }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/gcal/connect", "POST")).toHaveLength(1),
    );
    const [connect] = requestsTo(calls, "/gcal/connect", "POST");
    expect(await connect.clone().json()).toEqual({ return_to: "settings" });
  });
});

describe("the meeting notes", () => {
  it("offers Google's meeting notes as their own consent", async () => {
    vi.stubGlobal("location", locationDouble({ assign: vi.fn() }));
    const calls = stubApi({
      "POST /connectors/gdocs/connect": () =>
        jsonResponse({ authorize_url: "https://accounts.google/consent" }),
    });
    renderAccount([gmail, gcal]);
    const notes = await screen.findByTestId("connector-notes-missing");

    await userEvent.click(
      within(notes).getByRole("button", {
        name: englishCopy["connectors.notes.connect"],
      }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/gdocs/connect", "POST")).toHaveLength(1),
    );
    const [connect] = requestsTo(calls, "/gdocs/connect", "POST");
    expect(await connect.clone().json()).toEqual({ return_to: "settings" });
  });

  it("asks for the notes consent again when Google was refused the Docs scope", async () => {
    vi.stubGlobal("location", locationDouble({ assign: vi.fn() }));
    const calls = stubApi({
      "POST /connectors/gdocs/connect": () =>
        jsonResponse({ authorize_url: "https://accounts.google/consent" }),
    });
    renderAccount([
      gmail,
      gcal,
      {
        ...gdocs,
        scopes: ["https://www.googleapis.com/auth/userinfo.email"],
        concern: "notes_grant_missing",
      },
    ]);
    const notes = await screen.findByTestId("connector-gdocs");

    expect(
      within(notes).getByText(englishCopy["connectors.cannotReadNotes"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Reconnect to read meeting notes/),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Reconnect" }));
    await waitFor(() =>
      expect(requestsTo(calls, "/gdocs/connect", "POST")).toHaveLength(1),
    );
    expect(requestsTo(calls, "/gmail/connect", "POST")).toHaveLength(0);
  });

  it("says when the notes come from another Google account than the calendar", async () => {
    stubApi();
    renderAccount([
      gmail,
      gcal,
      {
        ...gdocs,
        account_label: "other@example.de",
        concern: "notes_account_mismatch",
      },
    ]);
    const notes = await screen.findByTestId("connector-gdocs");
    expect(
      within(notes).getByTestId("connector-notes-other-account"),
    ).toHaveTextContent(
      "Meeting notes are connected with other@example.de, and the calendar with lars@example.de.",
    );
  });

  it("stops the meeting notes alone, and the whole account with them", async () => {
    const calls = stubApi({
      "POST /disconnect": () => new Response(null, { status: 204 }),
    });
    renderAccount([gmail, gcal, gdocs]);
    const notes = await screen.findByTestId("connector-gdocs");
    expect(within(notes).getByText("Up to date")).toBeInTheDocument();

    await userEvent.click(
      within(notes).getByRole("button", {
        name: englishCopy["connectors.notes.stop"],
      }),
    );
    const confirm = await screen.findByRole("dialog", {
      name: englishCopy["connectors.notes.stopTitle"],
    });
    await userEvent.click(
      within(confirm).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(1),
    );
    const [alone] = requestsTo(calls, "/disconnect", "POST");
    expect(new URL(alone.url).pathname.endsWith("/gdocs/disconnect")).toBe(
      true,
    );

    await chooseAccountVerb("Disconnect");
    const whole = await screen.findByRole("dialog", {
      name: "Disconnect lars@example.de?",
    });
    await userEvent.click(
      within(whole).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(4),
    );
    const paths = requestsTo(calls, "/disconnect", "POST")
      .slice(1)
      .map((r) => new URL(r.url).pathname.split("/").at(-2));
    expect(new Set(paths)).toEqual(new Set(["gcal", "gdocs", "gmail"]));
  });
});

describe("the account's settings", () => {
  // The tag is one answer per connection. A mailbox with its calendar has three
  // rarer settings behind Advanced, and the summary says so while shut.
  it("counts what Advanced holds for a mailbox and its calendar", async () => {
    stubApi();
    renderAccount([gmail, gcal]);

    expect(
      await screen.findByRole("heading", {
        name: "Who sees mail from lars@example.de",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Advanced")).toBeInTheDocument();
    expect(screen.getByText("4 settings")).toBeInTheDocument();
  });

  it("keeps only the tag under a calendar with no mailbox", async () => {
    stubApi();
    renderAccount([gcal]);

    await screen.findByTestId("connector-gcal");
    expect(screen.queryByText("Advanced")).toBeNull();
    expect(screen.queryByText(/Who sees mail from/)).toBeNull();
  });
});

describe("the account's own verbs", () => {
  it("ends a stop whose services left the account, and keeps the follow-up connect", () => {
    const calls = stubApi({});
    const onStopped = vi.fn();
    const afterwards: ConnectAccountInput = {
      provider: "gmail",
      returnTo: "settings",
    };
    const [account] = accountsOf([gcal]);
    rtlRender(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <StopConfirm
            account={account}
            title="lars@example.de"
            stop={{ services: ["mail"], afterwards }}
            onClose={() => undefined}
            onStopped={onStopped}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onStopped).toHaveBeenCalledWith(afterwards);
    expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(0);
  });

  it("lets a running disconnect end the stop, once, when the account changes under it", async () => {
    let finish: (response: Response) => void = () => undefined;
    const calls = stubApi({
      "POST /disconnect": () =>
        new Promise<Response>((resolve) => {
          finish = resolve;
        }),
    });
    const onStopped = vi.fn();
    const afterwards: ConnectAccountInput = {
      provider: "gmail",
      returnTo: "settings",
    };
    const client = new QueryClient();
    const confirm = (connections: CaptureConnection[]) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <StopConfirm
            account={accountsOf(connections)[0]}
            title="lars@example.de"
            stop={{ services: ["mail"], afterwards }}
            onClose={() => undefined}
            onStopped={onStopped}
          />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const user = userEvent.setup();
    const view = rtlRender(confirm([gmail, gcal]));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(1),
    );

    view.rerender(confirm([gcal]));
    expect(onStopped).not.toHaveBeenCalled();

    finish(new Response(null, { status: 204 }));
    await waitFor(() => expect(onStopped).toHaveBeenCalledWith(afterwards));
    expect(onStopped).toHaveBeenCalledOnce();
  });

  it("keeps naming both services when one leaves during a running disconnect", async () => {
    let finish: (response: Response) => void = () => undefined;
    let first = true;
    stubApi({
      "POST /disconnect": () => {
        if (!first) {
          return new Response(null, { status: 204 });
        }
        first = false;
        return new Promise<Response>((resolve) => {
          finish = resolve;
        });
      },
    });
    const onStopped = vi.fn();
    const client = new QueryClient();
    const confirm = (connections: CaptureConnection[]) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <StopConfirm
            account={accountsOf(connections)[0]}
            title="lars@example.de"
            stop={{ services: ["mail", "calendar"], afterwards: null }}
            onClose={() => undefined}
            onStopped={onStopped}
          />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const user = userEvent.setup();
    const view = rtlRender(confirm([gmail, gcal]));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );

    view.rerender(confirm([gcal]));

    expect(screen.getByRole("dialog")).toHaveTextContent(
      /stops Mail and Calendar/,
    );
    finish(new Response(null, { status: 204 }));
    await waitFor(() => expect(onStopped).toHaveBeenCalledOnce());
  });

  it("names only what was confirmed when a service left before the confirm", async () => {
    let finish: (response: Response) => void = () => undefined;
    const calls = stubApi({
      "POST /disconnect": () =>
        new Promise<Response>((resolve) => {
          finish = resolve;
        }),
    });
    const onStopped = vi.fn();
    const user = userEvent.setup();
    rtlRender(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <StopConfirm
            account={accountsOf([gcal])[0]}
            title="lars@example.de"
            stop={{ services: ["mail", "calendar"], afterwards: null }}
            onClose={() => undefined}
            onStopped={onStopped}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(1),
    );

    expect(screen.getByRole("dialog")).not.toHaveTextContent(/Mail/);
    finish(new Response(null, { status: 204 }));
    await waitFor(() => expect(onStopped).toHaveBeenCalledOnce());
  });

  it("ends a stop whose disconnect failed once its service left the account", async () => {
    stubApi({
      "POST /disconnect": () => jsonResponse({ code: "internal" }, 500),
    });
    const onStopped = vi.fn();
    const afterwards: ConnectAccountInput = {
      provider: "gmail",
      returnTo: "settings",
    };
    const client = new QueryClient();
    const confirm = (connections: CaptureConnection[]) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <StopConfirm
            account={accountsOf(connections)[0]}
            title="lars@example.de"
            stop={{ services: ["mail"], afterwards }}
            onClose={() => undefined}
            onStopped={onStopped}
          />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const user = userEvent.setup();
    const view = rtlRender(confirm([gmail, gcal]));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );
    await waitFor(() =>
      expect(
        within(screen.getByRole("dialog")).getByRole("alert"),
      ).toBeInTheDocument(),
    );
    expect(onStopped).not.toHaveBeenCalled();

    view.rerender(confirm([gcal]));

    await waitFor(() => expect(onStopped).toHaveBeenCalledWith(afterwards));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("ends a later stop whose services left, after an earlier stop succeeded", async () => {
    stubApi({
      "POST /disconnect": () => new Response(null, { status: 204 }),
    });
    const onStopped = vi.fn();
    const afterwards: ConnectAccountInput = {
      provider: "gmail",
      returnTo: "settings",
    };
    const client = new QueryClient();
    const confirm = (
      connections: CaptureConnection[],
      stop: PendingStop | null,
    ) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <StopConfirm
            account={accountsOf(connections)[0]}
            title="lars@example.de"
            stop={stop}
            onClose={() => undefined}
            onStopped={onStopped}
          />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const user = userEvent.setup();
    const view = rtlRender(
      confirm([gmail, gcal], { services: ["mail"], afterwards: null }),
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );
    await waitFor(() => expect(onStopped).toHaveBeenCalledWith(null));
    view.rerender(confirm([gcal], null));

    view.rerender(confirm([gcal], { services: ["mail"], afterwards }));

    await waitFor(() => expect(onStopped).toHaveBeenCalledWith(afterwards));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("disconnects every service of the account after one confirm", async () => {
    const calls = stubApi({
      "POST /disconnect": () => new Response(null, { status: 204 }),
    });
    renderAccount([gmail, gcal]);
    await chooseAccountVerb("Disconnect");

    const dialog = await screen.findByRole("dialog", {
      name: "Disconnect lars@example.de?",
    });
    expect(
      within(dialog).getByText(/stops Mail and Calendar/),
    ).toBeInTheDocument();
    expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(0);
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(2),
    );
    const paths = requestsTo(calls, "/disconnect", "POST").map(
      (r) => new URL(r.url).pathname,
    );
    expect(paths.some((p) => p.endsWith("/gmail/disconnect"))).toBe(true);
    expect(paths.some((p) => p.endsWith("/gcal/disconnect"))).toBe(true);
  });

  it("stops only the service unticked in Change what it brings in", async () => {
    const calls = stubApi({
      "POST /disconnect": () => new Response(null, { status: 204 }),
    });
    renderAccount([gmail, gcal]);
    await chooseAccountVerb("Change what it brings in");

    const dialog = await screen.findByRole("dialog", {
      name: "What lars@example.de brings in",
    });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: /Calendar/ }),
    );
    await userEvent.click(within(dialog).getByRole("button", { name: "Save" }));

    const confirm = await screen.findByRole("dialog", {
      name: "Stop bringing in Calendar?",
    });
    await userEvent.click(
      within(confirm).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(1),
    );
    const [stop] = requestsTo(calls, "/disconnect", "POST");
    expect(new URL(stop.url).pathname.endsWith("/gcal/disconnect")).toBe(true);
  });

  it("asks the vendor for a service ticked in Change what it brings in", async () => {
    vi.stubGlobal("location", locationDouble({ assign: vi.fn() }));
    const calls = stubApi({
      "POST /connectors/gcal/connect": () =>
        jsonResponse({ authorize_url: "https://accounts.google/consent" }),
    });
    renderAccount([gmail]);
    await chooseAccountVerb("Change what it brings in");

    const dialog = await screen.findByRole("dialog", {
      name: "What lars@example.de brings in",
    });
    await userEvent.click(
      within(dialog).getByRole("checkbox", { name: /Calendar/ }),
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Continue to Google" }),
    );
    await waitFor(() =>
      expect(requestsTo(calls, "/gcal/connect", "POST")).toHaveLength(1),
    );
    expect(requestsTo(calls, "/disconnect", "POST")).toHaveLength(0);
  });
});
