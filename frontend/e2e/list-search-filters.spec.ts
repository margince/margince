// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { meFixture } from "../src/testing/mefixture";
import { E2E_ADMIN_GRANTS } from "./mockapi/fixtures";
import { mockApi, servePrincipal } from "./seed";

// The suggestions and View write the same address and request parameters.
test.use({ locale: "en-GB" });
// The owner it searches for lives in the mock fixtures, not on a live stack.
test.skip(Boolean(process.env.BASE_URL), "reads the mock API fixtures");
for (const screen of ["contacts", "companies", "deals", "leads"]) {
  for (const width of [390, 1440]) {
    for (const colorScheme of ["light", "dark"] satisfies (
      | "light"
      | "dark"
    )[]) {
      test(`${screen} filter search at ${width}px in ${colorScheme}`, async ({
        page,
      }, testInfo) => {
        await page.setViewportSize({ width, height: 1000 });
        await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
        await mockApi(page);
        await servePrincipal(page, {
          ...meFixture({ allow: E2E_ADMIN_GRANTS }),
          user: {
            ...meFixture().user,
            locale: "en",
          },
        });
        const requests: URL[] = [];
        page.on("request", (request) => {
          const url = new URL(request.url());
          if (url.pathname === `/v1/${screen}`) requests.push(url);
        });
        await page.goto(`/#/${screen}`);
        // The audit reads the list it searches, so it waits for the rows.
        await expect(page.locator(".lt-loading")).toHaveCount(0);
        const search = page.getByRole("combobox", {
          name: "Search",
          exact: true,
        });
        await search.fill("Lena");
        await expect(
          page.getByRole("option", { name: "Owner is Lena Fischer" }),
        ).toBeVisible();
        const audit = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
          .analyze();
        expect(audit.violations).toEqual([]);
        const screenshot = testInfo.outputPath("filter-suggestions.png");
        await page.screenshot({ path: screenshot });
        await testInfo.attach("filter-suggestions", {
          path: screenshot,
          contentType: "image/png",
        });
        // Deals pins Owner as a toolbar button; the other lists show a chip.
        const applied =
          screen === "deals"
            ? page.getByRole("button", { name: /^Lena Fischer ?, Owner/ })
            : page.getByRole("group", { name: "Owner: Lena Fischer" });
        await search.press("Escape");
        await expect(search).toHaveValue("Lena");
        await search.press("ArrowDown");
        await search.press("Enter");
        await expect(search).toHaveValue("");
        await expect(applied).toBeVisible();
        await expect(page).toHaveURL(/owner_id=u1/);
        await expect
          .poll(() =>
            requests.some(
              (url) =>
                url.searchParams.getAll("owner_id").length === 1 &&
                url.searchParams.get("owner_id") === "u1" &&
                !url.searchParams.get("q"),
            ),
          )
          .toBe(true);
        await page.reload();
        await expect(applied).toBeVisible();
      });
    }
  }
}
