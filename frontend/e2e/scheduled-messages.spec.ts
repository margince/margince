// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { expectShellRendered } from "./screens";
import { mockApi } from "./seed";
import { pageOverflow } from "./waits";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

test.describe("AC-scheduled-messages: the scheduled messages page", () => {
  // The rows are a fixture, so a live stack's own list would be replaced, not read.
  test.skip(Boolean(process.env.BASE_URL), "reads a mock fixture");
  const inHours = (hours: number) =>
    new Date(Date.now() + hours * 3_600_000).toISOString();
  const base = {
    scheduled_tz: "Europe/Berlin",
    to: ["anna.weber@brandt.example"],
    version: 1,
    created_at: "2026-01-01T09:00:00Z",
    updated_at: "2026-01-01T09:00:00Z",
  };
  const waiting = {
    ...base,
    id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
    status: "scheduled",
    scheduled_at: inHours(26),
    subject: "Das Angebot zur Verlängerung",
  };
  const held = {
    ...base,
    id: "019f7e65-fbf7-7114-b114-40af4af63ae9",
    status: "held",
    held_reason: "consent_withdrawn",
    scheduled_at: inHours(-20),
    subject: "Die Nachfrage",
  };
  const rowMenu = de["table.rowActions"].replace("{name}", waiting.subject);

  for (const width of [390, 1280]) {
    test(`meets AA, and a row's menu opens and closes from the keyboard at ${width}px`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.route(/\/v1\/scheduled-sends(\?.*)?$/, (route) =>
        route.fulfill({ json: [waiting, held] }),
      );
      await page.goto("/#/scheduled");
      await expectShellRendered(page);
      const trigger = page.getByRole("button", { name: rowMenu });
      await expect(trigger).toBeVisible();
      expect(await pageOverflow(page)).toEqual([]);
      await settleAnimations(page);
      await expectNoAaViolations(page, `scheduled messages (${width}px)`);

      await trigger.focus();
      await page.keyboard.press("Enter");
      const remove = page.getByRole("button", {
        name: de["sched.deleteFor"].replace("{subject}", waiting.subject),
      });
      await expect(remove).toBeVisible();
      await expectNoAaViolations(
        page,
        `scheduled messages, row menu open (${width}px)`,
      );
      await page.keyboard.press("Escape");
      await expect(remove).toHaveCount(0);
      await expect(trigger).toBeFocused();

      await page
        .getByRole("button", {
          name: new RegExp(`^${de["sched.view.attention"]}`),
        })
        .click();
      await expect(page.getByText(held.subject, { exact: true })).toBeVisible();
      await settleAnimations(page);
      await expectNoAaViolations(
        page,
        `scheduled messages, Needs you (${width}px)`,
      );
    });
  }
});
