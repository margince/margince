// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HostedWorklistDrawer } from "../components/hostedworklist";
import { en } from "../i18n/en";
import { announceAddressChanged } from "../lib/router";
import { jsonResponse, render, stubApi } from "../testing/brief.testkit";
import { homeDeals } from "../testing/home.fixtures";
import "../testing/homepieces";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function goTo(address: string) {
  act(() => {
    window.location.hash = address;
    announceAddressChanged();
  });
}

describe("Home's Worklist drawer over a record", () => {
  it("draws and reads nothing until the address opens it", async () => {
    window.location.hash = "#/contacts/c-1";
    const calls = stubApi({
      "GET /home/deals": () => jsonResponse(homeDeals([], [])),
    });
    render(<HostedWorklistDrawer />);
    await act(() => vi.dynamicImportSettled());
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(calls).toEqual([]);

    goTo("#/contacts/c-1?queue=1");
    expect(
      screen.getByRole("dialog", { name: en["brief.queue.title"] }),
    ).toBeTruthy();
  });

  it("goes when the address no longer opens it", async () => {
    window.location.hash = "#/contacts/c-1?queue=1";
    stubApi({ "GET /home/deals": () => jsonResponse(homeDeals([], [])) });
    render(<HostedWorklistDrawer />);
    await screen.findByRole("dialog", { name: en["brief.queue.title"] });
    goTo("#/contacts/c-1");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
