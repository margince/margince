// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  focusManager,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { ToastProvider } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { ChannelPanel } from "./channelpanel";

type ChannelLink = components["schemas"]["ChannelLink"];
type ChannelLinkState = components["schemas"]["ChannelLinkState"];
type Provider = components["schemas"]["MessengerProvider"];

const DEAL_ID = "018f3a1b-0000-7000-8000-00000000c201";
const LINK_PATH = `/v1/channel-links/deal/${DEAL_ID}`;

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function linkTo(slug: string, provider: Provider): ChannelLink {
  return {
    id: "018f3a1b-0000-7000-8000-00000000c202",
    provider,
    channel_slug: slug,
    channel_name: slug,
    channel_url: `https://chat.example.com/channels/${slug}`,
    verbosity: "important",
    status: "active",
    deal_id: DEAL_ID,
    created_at: "2026-12-01T09:00:00Z",
    send_crm_updates: false,
    can_send_crm_updates: provider !== "teams",
  };
}

// A chat server whose bot channels and link change between reads, as the
// chat and the posting review change them while the panel is open.
function chatServer(provider: Provider = "slack") {
  const server = {
    channels: [{ slug: "deal-acme", name: "deal-acme" }],
    state: { state: "none" } as ChannelLinkState,
    channelReads: 0,
    patches: [] as unknown[],
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path === "/v1/messenger/service")
        return jsonResponse({
          active_provider: provider,
          providers: [provider],
        });
      if (path === `${LINK_PATH}/channels`) {
        server.channelReads += 1;
        return jsonResponse({ channels: server.channels });
      }
      if (path === `${LINK_PATH}/delivery-preview` && server.state.link)
        return jsonResponse({
          link_id: server.state.link.id,
          version: 3,
          provider,
          workspace: "Example",
          channel_name: server.state.link.channel_name,
          audience: [{ id: "member-1", name: "Deal owner" }],
          overview_text: "Deal overview",
          update_text: "",
          pending_updates: 0,
          excluded_updates: 0,
          verbosity: server.state.link.verbosity,
        } satisfies components["schemas"]["ChannelDeliveryPreview"]);
      if (path !== LINK_PATH) throw new Error(`unstubbed: ${path}`);
      if (request.method === "POST") {
        const body = JSON.parse(await request.text());
        server.state = {
          state: "linked",
          link: linkTo(body.channel ?? "deal-new", provider),
        };
      }
      if (request.method === "PATCH" && server.state.link) {
        server.patches.push(JSON.parse(await request.text()));
        server.state = {
          state: "linked",
          link: { ...server.state.link, send_crm_updates: true },
        };
      }
      return jsonResponse(server.state);
    }),
  );
  return server;
}

function renderPanel() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  rtlRender(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <ChannelPanel recordType="deal" recordId={DEAL_ID} canEdit />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

async function openLinkDialog(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: en["channelLink.linkExisting"] }),
  );
  return screen.findByRole("dialog", { name: en["channelLink.linkExisting"] });
}

async function linkExisting(user: ReturnType<typeof userEvent.setup>) {
  const dialog = await openLinkDialog(user);
  expect(
    within(dialog).getByText(en["channelLink.postsStartOff"]),
  ).toBeVisible();
  await user.type(
    within(dialog).getByLabelText(new RegExp(en["channelLink.channelField"])),
    "deal-acme",
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["channelLink.linkCta"] }),
  );
}

afterEach(() => {
  focusManager.setFocused(undefined);
  cleanup();
  vi.unstubAllGlobals();
});

it("ends a link in the posting review, and Not now leaves posts off with the shortcut", async () => {
  const server = chatServer();
  renderPanel();
  const user = userEvent.setup();
  await linkExisting(user);
  const review = await screen.findByRole("dialog", {
    name: en["channelPreview.title"],
  });
  expect(await within(review).findByText("Deal owner")).toBeVisible();
  await user.click(
    within(review).getByRole("button", { name: en["channelPreview.notNow"] }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(server.patches).toEqual([]);
  expect(screen.getByText(new RegExp(en["channelLink.postOff"]))).toBeVisible();
  expect(
    screen.getByRole("button", { name: en["channelPreview.title"] }),
  ).toBeVisible();
});

it("turns posts on for the new link from the review it ends in", async () => {
  const server = chatServer();
  renderPanel();
  const user = userEvent.setup();
  await linkExisting(user);
  const review = await screen.findByRole("dialog", {
    name: en["channelPreview.title"],
  });
  await within(review).findByText("Deal owner");
  await user.click(
    within(review).getByRole("button", { name: en["channelPreview.enable"] }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(server.patches).toEqual([
    {
      send_crm_updates: true,
      expected_link_id: "018f3a1b-0000-7000-8000-00000000c202",
      expected_version: 3,
    },
  ]);
});

it("ends a created channel in the same posting review", async () => {
  chatServer();
  renderPanel();
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["channelLink.create"] }),
  );
  expect(
    await screen.findByRole("dialog", { name: en["channelPreview.title"] }),
  ).toBeVisible();
});

it("closes after linking a channel that cannot post, with no review", async () => {
  chatServer("teams");
  renderPanel();
  const user = userEvent.setup();
  await linkExisting(user);
  expect(
    await screen.findByRole("link", { name: /Open deal-acme/ }),
  ).toBeVisible();
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("reads the bot's channels on each open, on focus and on Refresh list", async () => {
  const server = chatServer();
  renderPanel();
  const user = userEvent.setup();
  let dialog = await openLinkDialog(user);
  await waitFor(() => expect(server.channelReads).toBe(1));
  server.channels = [
    ...server.channels,
    { slug: "deal-beta", name: "deal-beta" },
  ];
  act(() => {
    focusManager.setFocused(false);
    focusManager.setFocused(true);
  });
  await waitFor(() => expect(server.channelReads).toBe(2));
  await user.click(
    within(dialog).getByRole("button", { name: en["channelLink.refreshList"] }),
  );
  await waitFor(() => expect(server.channelReads).toBe(3));
  await user.click(
    within(dialog).getByRole("button", { name: en["create.cancel"] }),
  );
  dialog = await openLinkDialog(user);
  await waitFor(() => expect(server.channelReads).toBe(4));
  await user.click(
    within(dialog).getByLabelText(new RegExp(en["channelLink.channelField"])),
  );
  expect(
    await screen.findByRole("option", { name: "deal-beta" }),
  ).toBeVisible();
  // Three reads of the channel list, each with its own waiter: a ceiling of its own.
}, 30_000);

it("reads the bot's channels again when the window itself regains focus", async () => {
  const server = chatServer();
  renderPanel();
  const user = userEvent.setup();
  await openLinkDialog(user);
  await waitFor(() => expect(server.channelReads).toBe(1));
  act(() => {
    window.dispatchEvent(new Event("blur"));
    window.dispatchEvent(new Event("focus"));
  });
  await waitFor(() => expect(server.channelReads).toBe(2));
});
