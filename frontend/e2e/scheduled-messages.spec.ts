// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import {
  type Row,
  scheduledRoutes,
} from "../src/testing/scheduledsends.answers";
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

/** Answers the list, History and the send checks over one set of messages. */
async function serveQueue(page: Page, rows: readonly Row[]) {
  const answers = scheduledRoutes(() => rows);
  for (const [route, answer] of Object.entries(answers)) {
    const path = route.replace("GET ", "/v1");
    await page.route(
      (url) => url.pathname === path,
      async (request) =>
        request.fulfill({
          json: await answer(null, new URL(request.request().url())).json(),
        }),
    );
  }
}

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
    recipient_contacts: [
      {
        address: "anna.weber@brandt.example",
        contact: {
          id: "019f7e65-fbf7-7114-b114-40af4af63b00",
          name: "Dr. Anna-Katharina Weber-Hohenstein",
          company_name: "Brandt Automotive Zulieferer und Logistik GmbH",
        },
      },
    ],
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
      await serveQueue(page, [waiting, held]);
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

    test(`ticks rows by key and opens the bulk picker without overflow at ${width}px`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 900 });
      const later = {
        ...waiting,
        id: "019f7e65-fbf7-7114-b114-40af4af63aea",
        scheduled_at: inHours(50),
        subject: "Die Agenda für den Workshop",
      };
      await serveQueue(page, [waiting, later, held]);
      await page.goto("/#/scheduled");
      await expectShellRendered(page);
      const first = page.locator(`li[data-send="${waiting.id}"]`);
      await expect(first).toBeVisible();
      await first.focus();
      await page.keyboard.press("x");
      await page.keyboard.press("j");
      await expect(page.locator(`li[data-send="${later.id}"]`)).toBeFocused();
      await page.keyboard.press("x");
      const bulk = page.getByRole("button", {
        name: de["sched.bulkMoveFor_other"].replace("{count}", "2"),
      });
      await expect(bulk).toBeVisible();
      expect(await pageOverflow(page)).toEqual([]);
      await settleAnimations(page);
      await expectNoAaViolations(
        page,
        `scheduled messages, ticked (${width}px)`,
      );

      await bulk.focus();
      await page.keyboard.press("Enter");
      const picker = page.getByRole("dialog", {
        name: de["sched.bulkMoveFor_other"].replace("{count}", "2"),
      });
      await expect(picker).toBeVisible();
      await expect(picker.locator(":focus")).toHaveCount(1);
      expect(await pageOverflow(page)).toEqual([]);
      await expectNoAaViolations(
        page,
        `scheduled messages, bulk picker open (${width}px)`,
      );
      await page.keyboard.press("Escape");
      await expect(picker).toHaveCount(0);
      await expect(bulk).toBeFocused();
      await page.keyboard.press("Escape");
      await expect(bulk).toHaveCount(0);
      await expect(page.getByRole("checkbox", { checked: true })).toHaveCount(
        0,
      );
    });

    test(`loads History page by page without overflow at ${width}px`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 900 });
      const closed = Array.from({ length: 60 }, (_, n) => ({
        ...waiting,
        id: `019f7e65-fbf7-7114-b114-${String(n).padStart(12, "0")}`,
        status: "sent",
        sent_at: inHours(-1 - n),
        subject: `Wochenbericht ${n + 1}`,
      }));
      await serveQueue(page, [waiting, ...closed]);
      await page.goto("/#/scheduled");
      await expectShellRendered(page);
      await page
        .getByRole("button", { name: de["sched.view.history"] })
        .click();
      const rows = page.locator("li[data-send]");
      await expect(rows).toHaveCount(50);
      expect(await pageOverflow(page)).toEqual([]);
      const more = page.getByRole("button", { name: de["list.loadMore"] });
      await more.scrollIntoViewIfNeeded();
      await settleAnimations(page);
      await expectNoAaViolations(
        page,
        `scheduled messages, History (${width}px)`,
      );
      await more.click();
      await expect(rows).toHaveCount(60);
      await expect(more).toHaveCount(0);
      const weeks = await page
        .locator(".scheduledsends-dayname")
        .allTextContents();
      expect(new Set(weeks).size).toBe(weeks.length);
    });
  }
});
