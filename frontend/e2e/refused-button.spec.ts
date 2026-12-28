// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { expectNoAaViolations } from "./a11y";
import { mockApi } from "./seed";

/**
 * A button refused with a sentence, under a finger and under the keys. A real
 * browser decides what a tap focuses, where the tip lands beside the glass, and
 * whether the control, now a tab stop, is a target large enough for axe.
 */

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

const bookOn = (page: Page) =>
  page.getByRole("button", { name: de["scheduling.bookContact"] }).first();

test.describe("a refused verb on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("says why on a tap, inside the glass, until a tap elsewhere", async ({
    page,
  }) => {
    await page.goto("/#/leads/l-1");
    const book = bookOn(page);
    await expect(book).toHaveAttribute("aria-disabled", "true");
    // Forced: Playwright will not tap a control that says it is disabled.
    await book.tap({ force: true });

    const tip = page.getByRole("tooltip");
    await expect(tip).toHaveCount(1);
    await expect(tip).toContainText(de["lead.meetNeedsContact"]);
    await expect(tip).toBeInViewport({ ratio: 1 });
    await expect(page).toHaveURL(/#\/leads\/l-1$/);
    await expectNoAaViolations(page, "lead (refused verb's tip open, 390px)");

    await page.getByRole("heading", { name: "Jonas Petersen" }).tap();
    await expect(tip).toHaveCount(0);
  });

  test("raises no second copy of a reason printed right above it", async ({
    page,
  }) => {
    await page.goto("/#/settings/deals");
    const retire = page.getByRole("button", { name: de["pipeline.retire"] });
    await retire.tap({ force: true });
    await expect(retire).toBeFocused();
    await expect(page.getByRole("tooltip")).toHaveCount(0);
  });
});

test("the keyboard reaches a refused verb and hears why", async ({ page }) => {
  await page.goto("/#/companies");
  const create = page.getByRole("button", { name: de["create.company"] });
  await expect(create).toHaveAttribute("aria-disabled", "true");
  await page
    .getByRole("button", { name: de["record.moreActions"] })
    .first()
    .focus();
  await page.keyboard.press("Tab");
  await expect(create).toBeFocused();
  await expect(page.getByRole("tooltip")).toHaveCount(1);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("tooltip")).toHaveCount(0);
  await expect(create).toBeFocused();
});
