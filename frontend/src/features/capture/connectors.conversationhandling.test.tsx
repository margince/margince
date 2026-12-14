/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import {
  ConversationHandlingDialog,
  handlingGap,
  withHandling,
} from "./connectors.conversationhandling";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
  vi.restoreAllMocks();
});

const account = {
  id: "00000000-0000-4000-8000-0000000000a1",
  name: "Shop OA",
  readerTeamId: "00000000-0000-4000-8000-0000000000e1",
  teamName: "Sales desk",
};
const reader = "00000000-0000-4000-8000-000000000001";
const outsider = "00000000-0000-4000-8000-000000000002";
const members = [
  {
    id: reader,
    display_name: "Rita Reader",
    status: "active",
    is_agent: false,
    can_own_records: true,
  },
  {
    id: outsider,
    display_name: "Otto Outside",
    status: "active",
    is_agent: false,
    can_own_records: true,
  },
];
const policy = {
  chat_account_id: account.id,
  mode: "coordinator",
  routing: {},
  coordinator_id: reader,
  due_in_days: 2,
  timezone: "Asia/Ho_Chi_Minh",
};
const plan = {
  id: "00000000-0000-4000-8000-0000000000b1",
  name: "Zalo conversations",
  key: "chat_conversation",
  status: "enabled",
  owner_id: reader,
  params: policy,
  version: 3,
  created_at: "2026-09-01T09:00:00Z",
};

// The roster above names no teams, as it reads for anyone who does not
// administer members; the plan's own read names the account's readers.
function serve(saved?: object, read: () => object | undefined = () => saved) {
  const write = vi.fn((_body: unknown) =>
    jsonResponse({ automation: plan, reader_ids: [reader] }),
  );
  installFetchStub({
    "GET /me": meRoute({
      channel_connection: ["read", "update"],
      automation: ["read", "create", "update"],
    }),
    "GET /users": () =>
      jsonResponse({ data: members, page: { has_more: false } }),
    "GET /users/names": () => jsonResponse({ data: members }),
    [`GET /channel-connections/${account.id}/conversation-handling`]: () => {
      const current = read();
      return jsonResponse(
        current
          ? { automation: current, reader_ids: [reader] }
          : { reader_ids: [reader] },
      );
    },
    [`PUT /channel-connections/${account.id}/conversation-handling`]: write,
  });
  return write;
}

it("offers only the reader team and saves the plan against its version", async () => {
  const write = serve(plan);
  const closed = vi.fn();
  const user = userEvent.setup();
  renderWithQueryClient(
    <ConversationHandlingDialog account={account} onClose={closed} />,
  );
  const coordinator = await screen.findByRole("combobox", {
    name: new RegExp(en["inquiry.coordinator"]),
  });
  await user.click(coordinator);
  expect(
    await screen.findByRole("option", { name: "Rita Reader" }),
  ).toBeVisible();
  expect(
    screen.queryByRole("option", { name: "Otto Outside" }),
  ).not.toBeInTheDocument();
  await user.keyboard("{Escape}");
  await user.click(screen.getByRole("button", { name: en["inquiry.save"] }));
  await waitFor(() => expect(write).toHaveBeenCalledTimes(1));
  expect(write.mock.calls[0]?.[0]).toEqual({
    name: plan.name,
    policy,
    enabled: true,
    automation_id: plan.id,
    automation_version: 3,
  });
  expect(closed).toHaveBeenCalledOnce();
});

it("keeps a handling that is on unless Pause is pressed", async () => {
  const write = serve(plan);
  const user = userEvent.setup();
  renderWithQueryClient(
    <ConversationHandlingDialog account={account} onClose={vi.fn()} />,
  );
  await screen.findByRole("button", { name: en["inquiry.pause"] });
  expect(
    screen.queryByRole("button", { name: en["inquiry.enable"] }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: en["inquiry.savePaused"] }),
  ).not.toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: en["inquiry.pause"] }));
  await waitFor(() => expect(write).toHaveBeenCalledTimes(1));
  expect(write.mock.calls[0]?.[0]).toMatchObject({ enabled: false });
});

it("names what a new plan still needs instead of saving it", async () => {
  const write = serve();
  const user = userEvent.setup();
  renderWithQueryClient(
    <ConversationHandlingDialog account={account} onClose={vi.fn()} />,
  );
  await user.click(
    await screen.findByRole("button", { name: en["inquiry.enable"] }),
  );
  expect(
    await screen.findByText(/Required: Colleague, Coordinator/),
  ).toBeVisible();
  expect(write).not.toHaveBeenCalled();
});

it("saves against the version its draft was read at after a refetch brings a newer plan", async () => {
  let current: object = plan;
  const write = serve(plan, () => current);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const user = userEvent.setup();
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ConversationHandlingDialog account={account} onClose={vi.fn()} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await screen.findByRole("button", { name: en["inquiry.save"] });
  current = { ...plan, version: 4, params: { ...policy, due_in_days: 5 } };
  await client.refetchQueries({
    queryKey: ["conversation-handling", account.id],
  });
  await user.click(screen.getByRole("button", { name: en["inquiry.save"] }));
  await waitFor(() => expect(write).toHaveBeenCalledTimes(1));
  expect(write.mock.calls[0]?.[0]).toMatchObject({
    policy,
    automation_version: 3,
  });
});

it("puts the handling line after a row's facts, or alone on a row with none", () => {
  expect(withHandling("Read by Sales", undefined)).toBe("Read by Sales");
  expect(withHandling("Read by Sales", "One owner")).toBe(
    "Read by Sales · One owner",
  );
  expect(withHandling(null, "One owner")).toBe("One owner");
  expect(withHandling(null, undefined)).toBeNull();
});

it("says the handling gap only on a row that captures", () => {
  const gap = { gap: "Nobody is assigned new conversations." };
  expect(handlingGap("connected", gap)).toEqual([gap.gap]);
  expect(handlingGap("reauth_required", gap)).toEqual([]);
  expect(handlingGap("pending_approval", gap)).toEqual([]);
  expect(handlingGap("connected", { fact: "Rita answers" })).toEqual([]);
});
