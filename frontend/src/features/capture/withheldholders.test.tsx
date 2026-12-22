// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

// What the drawer says about the mailboxes holding a withheld email, one test
// per state the server can send, and what the button writes.

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ToastProvider } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import type { EmailHolder } from "./mailshareapi";
import { WithheldHolders } from "./withheldholders";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ACTIVITY = "01a05500-0000-7000-8000-0000000000a1";

const holder = (over: Partial<EmailHolder>): EmailHolder => ({
  kind: "member",
  name: "Mira Voss",
  left: false,
  ask_goes_to: "holder",
  request: "none",
  can_ask: true,
  ...over,
});

function draw(holders: EmailHolder[], locale: "en" | "de" | "vi" = "en") {
  const sent: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const method = request?.method ?? init?.method ?? "GET";
      const url = new URL(request ? request.url : String(input), "https://t.l");
      sent.push(`${method} ${url.pathname.replace(/^\/v1/, "")}`);
      return method === "DELETE"
        ? new Response(null, { status: 204 })
        : new Response(JSON.stringify({ holders }), {
            status: 201,
            headers: { "content-type": "application/json" },
          });
    }),
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial={locale}>
        <ToastProvider>
          <WithheldHolders activityId={ACTIVITY} holders={holders} />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return sent;
}

describe("the holder lines of a withheld email", () => {
  it("names the holder and offers to ask them", () => {
    draw([holder({})]);
    expect(screen.getByText("Held in Mira Voss's mailbox")).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "Ask Mira Voss to share" }),
    ).toBeTruthy();
  });

  it("asks every holder with one press, through the activity id", async () => {
    const sent = draw([holder({}), holder({ name: "Tao Lind" })]);
    await userEvent.click(
      screen.getByRole("button", {
        name: "Ask Mira Voss and Tao Lind to share",
      }),
    );
    await waitFor(() =>
      expect(sent).toContain(`POST /activities/${ACTIVITY}/mail-share-request`),
    );
  });

  it("shows when the colleague asked, and takes the ask back", async () => {
    const sent = draw([
      holder({
        request: "asked",
        can_ask: false,
        asked_at: "2026-09-03T10:00:00Z",
      }),
    ]);
    expect(screen.getByText(/^Asked on /)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Ask / })).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: en["email.withheld.withdraw"] }),
    );
    await waitFor(() =>
      expect(sent).toContain(
        `DELETE /activities/${ACTIVITY}/mail-share-request`,
      ),
    );
  });

  it("says the holder declined and offers no button", () => {
    draw([holder({ request: "declined", can_ask: false })]);
    expect(screen.getByText("Mira Voss declined to share this")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("marks a holder who left and sends the ask to their stand-in", () => {
    draw([holder({ left: true, ask_goes_to: "stand_in" })]);
    expect(screen.getByText("Held in Mira Voss's mailbox (left)")).toBeTruthy();
    expect(
      screen.getByRole("button", { name: en["email.withheld.askStandIn"] }),
    ).toBeTruthy();
  });

  it("tells a reader to ask an administrator when nobody took over", () => {
    draw([holder({ left: true, ask_goes_to: "nobody", can_ask: false })]);
    expect(screen.getByText(/Ask an administrator/)).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("names a shared mailbox and offers no button", () => {
    draw([
      holder({
        kind: "shared_mailbox",
        name: "sales@demo.test",
        ask_goes_to: "nobody",
        can_ask: false,
      }),
    ]);
    expect(
      screen.getByText("Held in the shared mailbox sales@demo.test"),
    ).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("draws nothing for a read seat that may not ask", () => {
    draw([holder({ can_ask: false })]);
    expect(screen.getByText("Held in Mira Voss's mailbox")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it.each([
    ["de", "Liegt im Postfach von Mira Voss"],
    ["vi", "Đang nằm trong hộp thư của Mira Voss"],
  ] as const)("speaks %s", (locale, line) => {
    draw([holder({ can_ask: false })], locale);
    expect(screen.getByText(line)).toBeTruthy();
  });
});
