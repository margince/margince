// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { settingsHealthHref } from "../settings/systemhealthnavigation";
import { systemFixHref } from "./home.systemfix";

const NONE = { aiActivity: false, automation: false, messagingAccounts: false };
const ALL = { aiActivity: true, automation: true, messagingAccounts: true };

it("sends AI and automation fixes to system health for a reader whose grants cannot open them", () => {
  const health = systemFixHref({ screen: "system_health" }, NONE);
  expect(systemFixHref({ screen: "ai_activity" }, NONE)).toBe(health);
  expect(systemFixHref({ screen: "automation" }, NONE)).toBe(health);
});

it("opens the AI and automation screens for a reader who holds their grants", () => {
  expect(systemFixHref({ screen: "ai_activity" }, ALL)).toContain(
    "model-calls",
  );
  expect(systemFixHref({ screen: "automation" }, ALL)).toContain("automations");
});

it("opens a messaging account's row under Messaging accounts for a reader who may change the accounts", () => {
  const id = "00000000-0000-4000-8000-000000000007";
  const href = systemFixHref(
    { screen: "messaging_accounts", record_id: id },
    ALL,
  );
  expect(href).toContain("integrations/telegram");
  expect(href).toContain(`record=${id}`);
});

it("sends a messaging account's fix to the capture checks of system health, which list each cause, for a reader who cannot change the accounts", () => {
  const id = "00000000-0000-4000-8000-000000000007";
  const href = systemFixHref(
    { screen: "messaging_accounts", record_id: id },
    NONE,
  );
  expect(href).toBe(settingsHealthHref("settings.captureHealth"));
  expect(href).not.toContain("record=");
});

it("names no record on system health, which opens none", () => {
  const id = "00000000-0000-4000-8000-000000000009";
  for (const screen of ["system_health", "ai_activity", "automation"] as const)
    expect(systemFixHref({ screen, record_id: id }, NONE)).not.toContain(
      "record=",
    );
});
