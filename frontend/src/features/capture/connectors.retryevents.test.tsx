// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { BusinessAccountsPanel } from "./connectors.business";
import { useConnectionWriting } from "./connectors.channelrows";
import { useRetryEvents } from "./connectors.retryevents";
import { TelegramBusinessRows } from "./connectors.telegrambusiness";

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

function host(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The result sits in the retried account's row: the smallest box around it
// that names the retried account does not name the other one.
function expectInRowOf(retried: string, other: string) {
  const line = screen.getByText(/^Queued 3 retained events/);
  let box: HTMLElement | null = line.parentElement;
  while (box && !(box.textContent ?? "").includes(retried)) {
    box = box.parentElement;
  }
  expect(box).not.toBeNull();
  expect(box?.textContent ?? "").not.toContain(other);
}

it("draws a WhatsApp Business retry result in the retried account's row", async () => {
  const accounts = [
    { id: "wa-1", displayPhoneNumber: "+49 170 1111111" },
    { id: "wa-2", displayPhoneNumber: "+49 170 2222222" },
  ].map((a) => ({
    ...a,
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
    lastErrorClass: "retained_events",
    failedEvents: true,
  }));
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/me"))
        return json(
          meFixture({
            allow: {
              channel_connection: ["read", "create", "update", "delete"],
            },
          }),
        );
      if (path.endsWith("/teams")) return json({ data: [team], page: {} });
      if (path.endsWith("/retry")) return json({ retried: 3 });
      return json({ data: accounts });
    }),
  );
  host(<BusinessAccountsPanel provider="whatsapp" />);
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 2222222" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.business.retryEvents"] }),
  );
  await screen.findByText(/^Queued 3 retained events/);
  expectInRowOf("+49 170 2222222", "+49 170 1111111");
});

it("draws a Telegram Business retry result in the retried account's row", async () => {
  const bot = {
    id: "018f3a1b-0000-7000-8000-0000000000d1",
    provider: "telegram",
    channelId: "555000111",
    channelLabel: "demo_sales_bot",
    status: "connected",
    version: 1,
  } as const;
  const base = {
    status: "connected",
    lastErrorClass: "retained_events",
    failedEvents: true,
    captureEnabled: true,
    connectedAt: "2026-03-02T10:00:00Z",
    approvedAt: "2026-03-03T10:00:00Z",
    seatId: "018f3a1b-0000-7000-8000-0000000000f1",
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  const accounts = [
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b2",
      accountId: "9002",
      ownerLabel: "Jonas Weiss",
    },
    {
      ...base,
      id: "018f3a1b-0000-7000-8000-0000000000b4",
      accountId: "9004",
      ownerLabel: "Ana Costa",
    },
  ];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      const key = `${request.method} ${pathname.replace(/^.*\/channel-connections/, "")}`;
      if (pathname.endsWith("/me"))
        return json(
          meFixture({
            allow: {
              channel_connection: ["read", "create", "update", "delete"],
            },
          }),
        );
      if (pathname.endsWith("/teams")) return json({ data: [team], page: {} });
      if (key === "GET /telegram-business") return json({ data: accounts });
      if (key.endsWith("/retry")) return json({ retried: 3 });
      return json({ data: [] });
    }),
  );
  host(<TelegramBusinessRows bot={bot} />);
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for Ana Costa" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.business.retryEvents"] }),
  );
  await screen.findByText(/^Queued 3 retained events/);
  expectInRowOf("Ana Costa", "Jonas Weiss");
});

it("marks the connection as writing until the retry lands, then marks its list stale", async () => {
  let answer: (response: Response) => void = () => {};
  vi.stubGlobal(
    "fetch",
    vi.fn(
      () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    ),
  );
  const listKey = ["business-accounts", "whatsapp"];
  const client = new QueryClient();
  client.setQueryData(listKey, { data: [] });
  const { result } = renderHook(
    () => ({
      retry: useRetryEvents(listKey),
      writing: useConnectionWriting("wa-1"),
      other: useConnectionWriting("wa-2"),
    }),
    {
      wrapper: ({ children }) => (
        <QueryClientProvider client={client}>{children}</QueryClientProvider>
      ),
    },
  );
  act(() => result.current.retry.mutate("wa-1"));
  await waitFor(() => expect(result.current.writing).toBe(true));
  expect(result.current.other).toBe(false);
  expect(client.getQueryState(listKey)?.isInvalidated).toBe(false);
  act(() => answer(json({ retried: 1 })));
  await waitFor(() => expect(result.current.writing).toBe(false));
  expect(client.getQueryState(listKey)?.isInvalidated).toBe(true);
});
