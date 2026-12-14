// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, it } from "vitest";
import { systemFixHref } from "./home.systemfix";

const NONE = { aiActivity: false, automation: false };
const ALL = { aiActivity: true, automation: true };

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

it("opens a messaging account's row under Messaging accounts, whatever the reader's grants", () => {
  const id = "00000000-0000-4000-8000-000000000007";
  const href = systemFixHref(
    { screen: "messaging_accounts", record_id: id },
    NONE,
  );
  expect(href).toContain("integrations/telegram");
  expect(href).toContain(`record=${id}`);
});
