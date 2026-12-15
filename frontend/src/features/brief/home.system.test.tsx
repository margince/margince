/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import type { HomeDeals } from "../../lib/homedeals";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { homeDeals } from "../../testing/home.fixtures";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { HomeDrawerTabs } from "./home.drawer";
import { HomeSystem } from "./home.system";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const ID = "00000000-0000-4000-8000-000000000042";

function answer(system: HomeDeals["system"], allow: GrantSpec = {}) {
  return stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow })),
    "GET /home/deals": () => jsonResponse(homeDeals([], [], { system })),
  });
}

it("lists each issue from the Home read and links its verb to its screen", async () => {
  const calls = answer({
    visible: true,
    state: { state: "loaded" },
    issues: [
      {
        id: "i1",
        kind: "capture",
        title: "sales@acme.example",
        occurrences: 3,
        fix: { screen: "system_health", record_id: ID },
      },
    ],
  });
  render(<HomeSystem />);
  expect(await screen.findByText("sales@acme.example")).toBeTruthy();
  expect(screen.getByText("sales@acme.example failed 3 times")).toBeTruthy();
  const fix = screen.getByRole("link", {
    name: new RegExp(en["home.system.verb.system_health"]),
  });
  expect(fix.getAttribute("href")).toContain("system-health");
  expect(fix.getAttribute("href")).not.toContain("record=");
  expect(calls.some((call) => call.path === "/worklist")).toBe(false);
});

it("names a messaging account's channel and cause, and opens its row under Messaging accounts", async () => {
  answer(
    {
      visible: true,
      state: { state: "loaded" },
      issues: [
        {
          id: "m1",
          kind: "messaging",
          title: "Acme support",
          occurrences: 1,
          messaging: { provider: "zalo_oa", concern: "token_refused" },
          fix: { screen: "messaging_accounts", record_id: ID },
        },
      ],
    },
    { channel_connection: ["read", "update"] },
  );
  render(<HomeSystem />);
  expect(await screen.findByText("Acme support")).toBeTruthy();
  expect(screen.getByText(en["home.system.provider.zalo_oa"])).toBeTruthy();
  expect(
    screen.getByText(en["home.system.messaging.token_refused"]),
  ).toBeTruthy();
  expect(screen.queryByText(en["home.system.kind.capture"])).toBeNull();
  const fix = screen.getByRole("link", {
    name: new RegExp(en["home.system.verb.messaging_accounts"]),
  });
  expect(fix.getAttribute("href")).toContain("integrations/telegram");
  expect(fix.getAttribute("href")).toContain(`record=${ID}`);
  expect(fix.getAttribute("href")).not.toContain("diagnostics");
});

it("sends a messaging fix to System health for a reader the accounts page withholds them from", async () => {
  answer(
    {
      visible: true,
      state: { state: "loaded" },
      issues: [
        {
          id: "m3",
          kind: "messaging",
          title: "Acme support",
          occurrences: 1,
          messaging: { provider: "zalo_oa", concern: "token_refused" },
          fix: { screen: "messaging_accounts", record_id: ID },
        },
      ],
    },
    // Integrations opens on the webhook grant, yet the accounts stay withheld.
    { channel_connection: ["read"], webhook_subscription: ["update"] },
  );
  render(<HomeSystem />);
  expect(await screen.findByText("Acme support")).toBeTruthy();
  const fix = screen.getByRole("link", {
    name: new RegExp(en["home.system.verb.messaging_accounts"]),
  });
  expect(fix.getAttribute("href")).toContain("diagnostics");
  expect(fix.getAttribute("href")).not.toContain("integrations/telegram");
});

it("reads a channel or cause this build does not know as a plain issue", async () => {
  // Through JSON, as a newer server sends it: the words are outside the contract's unions.
  const newer: HomeDeals["system"] = JSON.parse(
    JSON.stringify({
      visible: true,
      state: { state: "loaded" },
      issues: [
        {
          id: "m2",
          kind: "messaging",
          title: "Acme support",
          occurrences: 2,
          messaging: { provider: "line", concern: "quota_reached" },
          fix: { screen: "messaging_accounts", record_id: ID },
        },
      ],
    }),
  );
  answer(newer);
  render(<HomeSystem />);
  expect(await screen.findByText("Acme support failed 2 times")).toBeTruthy();
  expect(screen.getByText(en["home.system.kind.messaging"])).toBeTruthy();
  expect(screen.queryByText(en["common.unknownValue"])).toBeNull();
});

it.each(["partial", "failed"] as const)(
  "does not draw a %s read with no issues as an all-clear",
  async (state) => {
    answer({
      visible: true,
      issues: [],
      state: { state, failed_sources: ["mail"] },
    });
    render(<HomeSystem />);
    await screen.findByText(state === "failed" ? en["state.failed"] : /Mail/);
    expect(screen.queryByText(en["worklist.clear.system"])).toBeNull();
  },
);

it("keeps the System tab for a read that did not answer in full", async () => {
  answer({
    visible: true,
    issues: [],
    state: { state: "partial", failed_sources: ["mail"] },
  });
  render(<HomeDrawerTabs />);
  expect(await screen.findByRole("button", { name: /^System/ })).toBeTruthy();
});

it("says there are no unresolved issues only for a read that answered", async () => {
  answer({ visible: true, issues: [], state: { state: "loaded" } });
  render(<HomeSystem />);
  expect(await screen.findByText(en["worklist.clear.system"])).toBeTruthy();
});

it("says identical failures once, with their summed count, and opens their screen rather than one record", async () => {
  const failed = (id: string, record: string) => ({
    id,
    kind: "ai_work" as const,
    occurrences: 1,
    fix: { screen: "system_health" as const, record_id: record },
  });
  answer({
    visible: true,
    state: { state: "loaded" },
    issues: [failed("a1", "r1"), failed("a2", "r2"), failed("a3", "r3")],
  });
  render(<HomeSystem />);
  const kind = en["home.system.kind.ai_work"];
  expect(await screen.findByText(`${kind} failed 3 times`)).toBeTruthy();
  const fixes = screen.getAllByRole("link", {
    name: new RegExp(en["home.system.verb.system_health"]),
  });
  expect(fixes).toHaveLength(1);
  expect(fixes[0]?.getAttribute("href")).toContain("system-health");
  expect(fixes[0]?.getAttribute("href")).not.toContain("r1");
});
