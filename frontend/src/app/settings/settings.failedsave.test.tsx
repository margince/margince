/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, type Mock, vi } from "vitest";
import { App } from "../../App";
import { en } from "../../i18n/en";
import { memoryStorage, teardownApp } from "../../testing/appharness";
import { meFixture } from "../../testing/mefixture";
import {
  jsonResponse,
  pressProfileSave,
  render,
  settingsBackend,
} from "../../testing/settings.testkit";
// Loaded while the file is collected, so no case waits on a screen's first import.
import "../../App.settings";
import "../../features/settings/account-settings";
import "./settings";

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  window.location.hash = "#/settings/account";
});

afterEach(teardownApp);

const unavailable = () => jsonResponse({ code: "service_unavailable" }, 503);
const unreachable = (): Response => {
  throw new TypeError("Failed to fetch");
};

// The whole app, because the boundary around it is what a refused session read
// replaces. `answers` are the endpoints below /v1/me once the outage starts.
async function openAccount(user: UserEvent) {
  const backend = settingsBackend();
  let answers: Readonly<Record<string, () => Response | Promise<Response>>> =
    {};
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      const path = /\/v1\/me(\/[a-z-]+)?$/.exec(url);
      const outage = path ? answers[path[1] ?? "/"] : undefined;
      return outage ? outage() : backend(input);
    }),
  );
  const { client } = render(<App />);
  const display = await screen.findByRole("textbox", {
    name: en["settings.displayName"],
  });
  const greeting = screen.getByRole("textbox", {
    name: en["settings.greetingName"],
  });
  await waitFor(() => expect(display).not.toHaveValue(""));
  await user.clear(display);
  await user.type(display, "Grace Hopper");
  await user.type(greeting, "Grace");
  return {
    client,
    display,
    greeting,
    startOutage: (next: typeof answers) => {
      answers = next;
    },
  };
}

// Settled once the session read has been refused and the app has drawn it.
async function afterRefusedRead(read: Mock) {
  await waitFor(() => expect(read).toHaveBeenCalled());
  await act(async () => {
    await Promise.allSettled(read.mock.results.map((result) => result.value));
  });
}

it("keeps every draft on the page when its writes and the session read all fail", async () => {
  const user = userEvent.setup();
  const { display, greeting, startOutage } = await openAccount(user);
  const zone = screen.getByRole("combobox", {
    name: en["account.timezoneLabel"],
  });
  await user.click(zone);
  await user.keyboard("New York{Enter}");

  const read = vi.fn(unavailable);
  startOutage({
    "/": read,
    "/display-name": unavailable,
    "/timezone": unavailable,
  });
  await user.click(pressProfileSave());
  await afterRefusedRead(read);

  expect(display).toBeInTheDocument();
  expect(display).toHaveValue("Grace Hopper");
  expect(greeting).toHaveValue("Grace");
  expect(zone).toHaveTextContent("New York");
});

it("keeps the greeting draft when the display name lands and all else fails", async () => {
  const user = userEvent.setup();
  const { display, greeting, startOutage } = await openAccount(user);
  const read = vi.fn(unavailable);
  startOutage({
    "/": read,
    "/display-name": () =>
      jsonResponse({ ...meFixture().user, display_name: "Grace Hopper" }),
    "/greeting-name": unavailable,
  });
  await user.click(pressProfileSave());
  await afterRefusedRead(read);

  expect(greeting).toBeInTheDocument();
  expect(greeting).toHaveValue("Grace");
  const bar = screen.getByRole("region", { name: en["saveBar.unsaved"] });
  expect(within(bar).getByRole("alert")).toBeVisible();
  await user.click(screen.getByRole("button", { name: en["saveBar.discard"] }));
  expect(display).toHaveValue("Grace Hopper");
  expect(greeting).toHaveValue("");
});

const FAILURES: [string, () => Response][] = [
  ["answers 503", unavailable],
  ["loses its connection", unreachable],
];

it.each(FAILURES)(
  "keeps the other drafts when the time zone lands and the session read after it %s",
  async (_, failure) => {
    const user = userEvent.setup();
    const { display, greeting, startOutage } = await openAccount(user);
    await user.click(
      screen.getByRole("combobox", { name: en["account.timezoneLabel"] }),
    );
    await user.keyboard("New York{Enter}");
    const read = vi.fn(failure);
    startOutage({
      "/": read,
      "/timezone": () => jsonResponse(meFixture().user),
      "/display-name": unavailable,
      "/greeting-name": unavailable,
    });
    await user.click(pressProfileSave());
    await afterRefusedRead(read);

    expect(
      await screen.findByText(en["connectivity.unconfirmed.title"]),
    ).toBeVisible();
    expect(display).toBeInTheDocument();
    expect(display).toHaveValue("Grace Hopper");
    expect(greeting).toHaveValue("Grace");
  },
);

it("takes the notice away, and no draft, once a retry is answered", async () => {
  const user = userEvent.setup();
  const { client, display, startOutage } = await openAccount(user);
  startOutage({ "/": unavailable });
  await act(() => client.refetchQueries({ queryKey: ["me"], exact: true }));
  await screen.findByText(en["connectivity.unconfirmed.body"]);

  startOutage({});
  const [retry] = screen.getAllByRole("button", { name: en["common.retry"] });
  await user.click(retry);

  await waitFor(() =>
    expect(screen.queryByText(en["connectivity.unconfirmed.title"])).toBeNull(),
  );
  expect(display).toBeInTheDocument();
  expect(display).toHaveValue("Grace Hopper");
});

const savedName = () =>
  jsonResponse({ ...meFixture().user, display_name: "Grace Hopper" });

it("says the session is unconfirmed until /me answers, though a name lands in the outage", async () => {
  const user = userEvent.setup();
  const { client, startOutage } = await openAccount(user);
  startOutage({ "/": unavailable });
  await act(() => client.refetchQueries({ queryKey: ["me"], exact: true }));
  let recover: () => void = () => undefined;
  const recovered = new Promise<void>((resolve) => {
    recover = resolve;
  });
  const read = vi.fn(() => recovered.then(() => jsonResponse(meFixture())));
  const write = vi.fn(savedName);
  startOutage({
    "/": read,
    "/display-name": write,
    "/greeting-name": unavailable,
  });
  const notice = await screen.findByText(en["connectivity.unconfirmed.title"]);
  await user.click(pressProfileSave());

  await waitFor(() => expect(write).toHaveBeenCalled());
  await waitFor(() => expect(client.isMutating()).toBe(0));
  await waitFor(() => expect(read).toHaveBeenCalled());
  // The same node: a notice that went and came back would have let reads start.
  expect(screen.getByText(en["connectivity.unconfirmed.title"])).toBe(notice);

  await act(async () => recover());
  await waitFor(() => expect(notice).not.toBeInTheDocument());
});

it("stays on sign-in when a name saved before the session ended lands after it", async () => {
  const user = userEvent.setup();
  const { client, startOutage } = await openAccount(user);
  let land: (response: Response) => void = () => undefined;
  const refused = () => jsonResponse({ code: "unauthorized" }, 401);
  const write = vi.fn(
    () =>
      new Promise<Response>((resolve) => {
        land = resolve;
      }),
  );
  startOutage({
    "/": refused,
    "/display-name": write,
    "/greeting-name": refused,
  });
  await user.click(pressProfileSave());
  await waitFor(() => expect(write).toHaveBeenCalled());
  await act(() => client.refetchQueries({ queryKey: ["me"], exact: true }));
  await screen.findByRole("heading", { name: en["auth.loginTitle"] });

  // A read this name set off would hang here, with the page back on screen.
  const read = vi.fn(() => new Promise<Response>(() => undefined));
  startOutage({ "/": read });
  await act(async () => land(savedName()));
  await waitFor(() => expect(client.isMutating()).toBe(0));
  expect(read).not.toHaveBeenCalled();
  expect(
    screen.getByRole("heading", { name: en["auth.loginTitle"] }),
  ).toBeVisible();
  expect(client.getQueryState(["me"])?.status).toBe("error");
});
