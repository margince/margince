// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { type ChannelReplyProps, useChannelReply } from "../lib/channelreply";
import { STORAGE_KEYS, writeStored } from "../lib/storage";
import { memoryStorage, renderApp, teardownApp } from "../testing/appharness";
import { meFixture } from "../testing/mefixture";
import { day, jsonResponse, row } from "../testing/worklist.testkit";
import { ChannelReplyHost } from "./channelreplyhost";

// The app shell starts the brief's idle preload, which imports chunks after
// the last case ends. A worker that closes mid-import fails the shard.
vi.mock("../features/brief/brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<
    typeof import("../features/brief/brief.deferred")
  >()),
  warmWhenIdle: () => {},
}));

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

function ReplyRow({ target }: { target: ChannelReplyProps }) {
  const reply = useChannelReply();
  return reply === null ? <p>no host</p> : reply(target);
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

function renderUnder(host: boolean, target = CLOSED_CHAT) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        {host ? (
          <ChannelReplyHost>
            <ReplyRow target={target} />
          </ChannelReplyHost>
        ) : (
          <ReplyRow target={target} />
        )}
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("keeps the prepared action visible while the composer loads", async () => {
  serveShell();
  const name = en["worklist.verb.draft_follow_up_now"];
  renderUnder(true, {
    activityId: "proposal",
    entityType: "deal",
    entityId: "offer",
    kind: "email",
    prepared: { label: name, intent: "Ask about the proposal" },
  });
  const action = () => screen.getByRole("button", { name });
  expect(action().getAttribute("aria-disabled")).toBe("true");
  await waitFor(() =>
    expect(action().getAttribute("aria-disabled")).not.toBe("true"),
  );
});

describe("the shell's Reply to a chat message", () => {
  it("hands a surface under the host the composer's Reply", async () => {
    serveShell();
    renderUnder(true);
    const reply = await screen.findByRole("button", {
      name: en["compose.reply"],
    });
    expect(reply.hasAttribute("disabled")).toBe(true);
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
    expect(reply.hasAttribute("disabled")).toBe(true);
  });
});
