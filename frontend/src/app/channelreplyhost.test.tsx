// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { type ReactNode, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ComposeDockProvider } from "../features/mail/composedock";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import {
  type ChannelReplyProps,
  useChannelReply,
  useHostedCompose,
} from "../lib/channelreply";
import { STORAGE_KEYS, writeStored } from "../lib/storage";
import { memoryStorage, renderApp, teardownApp } from "../testing/appharness";
import { meFixture } from "../testing/mefixture";
import { day, jsonResponse, row } from "../testing/worklist.testkit";
import { ChannelReplyHost } from "./channelreplyhost";

// A business chat whose window has closed keeps a disabled Reply, so the
// button shows without opening the composer.
const CLOSED_CHAT: ChannelReplyProps = {
  activityId: "a-chat",
  kind: "message",
  channelProvider: "telegram",
  entityType: "contact",
  entityId: "p-1",
  businessReply: { anchor_id: "a-chat", refusal: "window_closed" },
};

function ChatMessageRow() {
  const reply = useChannelReply();
  return reply === null ? <p>no host</p> : reply(CLOSED_CHAT);
}

function RecordPage() {
  const compose = useHostedCompose();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Write
      </button>
      {compose?.({
        entityType: "deal",
        entityId: "deal-1",
        open,
        onClose: () => setOpen(false),
      })}
    </>
  );
}

// The session grants activity writes; the day holds one closed business chat;
// every other read answers 503, so no other screen draws past its error state.
function serveShell() {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      if (path === "/me")
        return jsonResponse(
          meFixture({ allow: { activity: ["read", "create"] } }),
        );
      if (path === "/worklist")
        return jsonResponse(
          day({
            queue: [
              row({
                id: "reply-task",
                title: "Reply to customer message",
                task_type: "reply",
                subject: { type: "contact", id: "p-1", label: "Dana Buyer" },
                business_reply: {
                  provider: "telegram",
                  account: "Sales desk",
                  received_at: "2026-11-30T09:15:00Z",
                  thread_key: "telegram:biz:880001:990001",
                  preview: "Can we move the delivery to Thursday?",
                  reply: { anchor_id: "a-chat", refusal: "window_closed" },
                },
              }),
            ],
            summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
          }),
        );
      return new Response(JSON.stringify({ code: "service_unavailable" }), {
        status: 503,
        headers: { "Content-Type": "application/problem+json" },
      });
    }),
  );
}

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  vi.stubGlobal("scrollTo", vi.fn());
});

afterEach(async () => {
  cleanup();
  await teardownApp();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function renderUnder(host: boolean) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        {host ? (
          <ChannelReplyHost>
            <ChatMessageRow />
          </ChannelReplyHost>
        ) : (
          <ChatMessageRow />
        )}
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("the shell's Reply to a chat message", () => {
  it("hands a surface under the host the composer's Reply", async () => {
    serveShell();
    renderUnder(true);
    const reply = await screen.findByRole("button", {
      name: en["compose.reply"],
    });
    expect(reply.getAttribute("aria-disabled")).toBe("true");
  });

  it("offers nothing to a surface outside any host", () => {
    renderUnder(false);
    expect(screen.getByText("no host")).toBeTruthy();
  });

  // The Worklist row draws Reply only through the host, and draws nothing
  // without one, so only the real shell proves the host is mounted.
  it("reaches the Worklist row through the app's own shell", async () => {
    writeStored(STORAGE_KEYS.sessionSeen, "1");
    writeStored(
      { family: STORAGE_KEYS.onboardingComplete, member: meFixture().user.id },
      "1",
    );
    serveShell();
    window.location.hash = "#/worklist/unassigned";
    renderApp();
    const reply = await screen.findByRole(
      "button",
      { name: en["compose.reply"] },
      { timeout: 10_000 },
    );
    expect(reply.getAttribute("aria-disabled")).toBe("true");
  });
});

describe("the shell's composer for a record page", () => {
  it("docks on the press, so it outlives a page the reader leaves at once", async () => {
    serveShell();
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const app = (page: ReactNode) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <ComposeDockProvider>
            <ChannelReplyHost>{page}</ChannelReplyHost>
          </ComposeDockProvider>
        </LocaleProvider>
      </QueryClientProvider>
    );
    const { rerender } = render(app(<RecordPage />));
    fireEvent.click(screen.getByRole("button", { name: "Write" }));
    rerender(app(<p>the next page</p>));
    expect(
      await screen.findByRole("dialog", undefined, { timeout: 10_000 }),
    ).toBeTruthy();
  });
});
