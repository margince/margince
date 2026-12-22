/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useEffect } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion, useToast } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { navigate } from "../lib/router";
import { installFetchStub, meRoute } from "../testing/story-utils";
import { AccountMenu } from "./account";
import { NotificationBell } from "./notificationbell";
import { notice, noticesRoute } from "./notifications.storykit";

beforeEach(() => {
  vi.stubGlobal("fetch", globalThis.fetch);
  globalThis.location.hash = "#/home";
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.location.hash = "";
});

function Added() {
  const toast = useToast();
  useEffect(() => {
    toast.show("Deal added", {
      action: {
        kind: "open",
        label: "Open",
        onAct: () => navigate({ screen: "deals", id: "d-1" }),
      },
    });
  }, [toast]);
  return null;
}

const CHROME: readonly (readonly [string, ReactNode, RegExp])[] = [
  ["the notification centre", <NotificationBell key="bell" />, /^Notif/],
  ["the account menu", <AccountMenu key="account" />, /Account$/],
];

describe.each(CHROME)("%s", (_, chrome, trigger) => {
  it("closes when a toast takes the reader to another page", async () => {
    installFetchStub({
      "GET /me": meRoute({}),
      ...noticesRoute([notice("n1", "A lead is past its deadline")]),
    });
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ToastProvider>
            {chrome}
            <Added />
            <ToastRegion />
          </ToastProvider>
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const opener = await screen.findByRole("button", { name: trigger });
    await user.click(opener);
    expect(opener.getAttribute("aria-expanded")).toBe("true");

    await user.click(screen.getByRole("button", { name: "Open" }));

    await waitFor(() =>
      expect(opener.getAttribute("aria-expanded")).toBe("false"),
    );
  });
});
