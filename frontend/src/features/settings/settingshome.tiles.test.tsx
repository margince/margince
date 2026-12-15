// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { settingsReach } from "../../lib/settingscatalog";
import { meFixture } from "../../testing/mefixture";
import { newClient, renderWith } from "../../testing/shellharness";
import { SettingsHome } from "./settingshome";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("draws the automations tile by its name alone and keeps the others' captions", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("{}", { status: 404 })),
  );
  const snapshot = meFixture({
    roles: ["admin"],
    rowScope: "all",
    allow: {
      automation: ["read", "create", "update", "delete"],
      custom_field: ["read", "create", "update", "delete"],
    },
  });
  const client = newClient();
  client.setQueryData(["me"], snapshot);
  renderWith(client, <SettingsHome reach={settingsReach(snapshot)} />);

  const tile = await screen.findByRole("link", {
    name: en["settings.tab.automations"],
  });
  expect(tile.querySelector(".t-caption")).toBeNull();
  expect(tile.textContent).not.toContain(en["settings.page.automations.sub"]);

  const records = screen.getByRole("link", {
    name: new RegExp(en["settings.tab.records"]),
  });
  expect(records.textContent).toContain(en["settings.page.records.sub"]);
});
