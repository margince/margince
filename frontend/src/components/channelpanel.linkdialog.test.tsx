// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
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
import { afterEach, expect, it, vi } from "vitest";
import { pickOption } from "../design-system/select-testing";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { ChannelPanel } from "./channelpanel";

const DEAL_ID = "018f3a1b-0000-7000-8000-00000000c001";
const LINK_PATH = `/v1/channel-links/deal/${DEAL_ID}`;

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stub(
  channels: "ok" | "fail",
  service = { active_provider: "slack", providers: ["dispact", "slack"] },
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path === "/v1/messenger/service") return jsonResponse(service);
      if (path === `${LINK_PATH}/channels`) {
        return channels === "ok"
          ? jsonResponse({
              channels: [{ slug: "C_ACME", name: "deal-acme-renewal" }],
            })
          : jsonResponse(
              {
                type: "about:blank",
                title: "Bad Gateway",
                status: 502,
                detail: "provider unavailable",
              },
              502,
            );
      }
      if (path === LINK_PATH && request.method === "GET")
        return jsonResponse({ state: "none" });
      throw new Error(`unstubbed: ${request.method} ${path}`);
    }),
  );
}

function renderPanel() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  rtlRender(
    <QueryClientProvider client={queryClient}>
      <LocaleProvider initial="en">
        <ChannelPanel recordType="deal" recordId={DEAL_ID} canEdit />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return queryClient;
}

const channelField = new RegExp(en["channelLink.channelField"]);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("says under the channel field that the bot's channels could not be read, and still takes a typed name", async () => {
  stub("fail");
  renderPanel();
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: en["channelLink.linkExisting"] }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(await within(dialog).findByText("provider unavailable")).toBeVisible();
  expect(
    within(dialog).getByRole("button", { name: en["common.retry"] }),
  ).toBeVisible();
  const field = within(dialog).getByLabelText(channelField);
  await user.type(field, "deal-acme");
  expect(field).toHaveValue("deal-acme");
});

it("starts from an empty form after Cancel", async () => {
  stub("ok");
  renderPanel();
  const user = userEvent.setup();
  const open = await screen.findByRole("button", {
    name: en["channelLink.linkExisting"],
  });
  await user.click(open);
  let dialog = await screen.findByRole("dialog");
  await user.type(within(dialog).getByLabelText(channelField), "abandoned");
  await user.click(
    within(dialog).getByRole("checkbox", { name: en["channelLink.summarize"] }),
  );
  await pickOption(
    user,
    within(dialog).getByRole("combobox", { name: en["channelLink.verbosity"] }),
    en["channelLink.verbosity.silent"],
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["create.cancel"] }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  await user.click(open);
  dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByLabelText(channelField)).toHaveValue("");
  expect(
    within(dialog).getByRole("checkbox", { name: en["channelLink.summarize"] }),
  ).toBeChecked();
  expect(
    within(dialog).getByRole("combobox", { name: en["channelLink.verbosity"] }),
  ).toHaveTextContent(en["channelLink.verbosity.important"]);
});

it("drops the required error on Cancel, as the close button does", async () => {
  stub("ok");
  renderPanel();
  const user = userEvent.setup();
  const open = await screen.findByRole("button", {
    name: en["channelLink.linkExisting"],
  });
  await user.click(open);
  let dialog = await screen.findByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", { name: en["channelLink.linkCta"] }),
  );
  await waitFor(() =>
    expect(within(dialog).getByLabelText(channelField)).toHaveAttribute(
      "aria-invalid",
      "true",
    ),
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["create.cancel"] }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  await user.click(open);
  dialog = await screen.findByRole("dialog");
  expect(within(dialog).getByLabelText(channelField)).not.toHaveAttribute(
    "aria-invalid",
    "true",
  );
});
