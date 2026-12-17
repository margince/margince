// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { brandt } from "./mockapi/fixtures";
import { page as listPage } from "./mockapi/server";
import { expectShellRendered } from "./screens";
import { mockApi } from "./seed";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

test("AC-companies-2: the Contacts column keeps to its count at 1440, and the hidden holders’ sentence opens on a press and meets AA", async ({
  page,
}) => {
  test.skip(
    Boolean(process.env.BASE_URL),
    "The hidden holders come from a mock companies fixture.",
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.route(/\/v1\/companies(\?.*)?$/, (route) =>
    route.fulfill({
      json: listPage([
        {
          ...brandt,
          owner_id: "u1",
          contact_count: 0,
          open_deal_count: 2,
          hidden_contact_holders: [
            { user_id: "u-2", display_name: "Rosie Abel" },
            { user_id: "u-3", display_name: "Max Ude" },
            { user_id: "u-4", display_name: "Minh Tran" },
            { user_id: "u-5", display_name: "Dana Kroll" },
          ],
        },
      ]),
    }),
  );
  await page.goto("/#/companies");
  await expectShellRendered(page);
  const press = page.getByRole("button", {
    name: "4 Mitglieder haben hier Kontakte, die du nicht sehen kannst",
  });
  await expect(press).toBeVisible();
  await settleAnimations(page);

  // The faces sit beside the count and set no width, so the columns after
  // Contacts stay inside the list's body.
  const edge = await page
    .locator(".lt-scroll")
    .evaluate((body) => body.getBoundingClientRect().right);
  for (const header of [
    de["company.openDealCount"],
    de["list.signal"],
    de["list.owner"],
  ]) {
    const box = await page
      .getByRole("columnheader", { name: header })
      .boundingBox();
    expect(box, `${header} has a header on screen`).not.toBeNull();
    expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(edge + 1);
  }

  await press.click();
  await expect(
    page.getByText(
      "Rosie Abel, Max Ude, Minh Tran und Dana Kroll haben hier Kontakte, die du nicht sehen kannst. Frage nach einer Vorstellung.",
    ),
  ).toBeVisible();
  await expect(page).toHaveURL(/#\/companies(\?|$)/);
  await expectNoAaViolations(page, "companies — the hidden holders open");
  await page.keyboard.press("Escape");
  await expect(press).toBeFocused();
});
