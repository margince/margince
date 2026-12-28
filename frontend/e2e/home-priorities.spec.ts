// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, test } from "@playwright/test";
import { en } from "../src/i18n/en";
import type { HomeDeals } from "../src/lib/homedeals";
import { homeWalkDeals } from "./mockapi/home";
import { mockApi } from "./seed";

for (const width of [1280, 390]) {
  test(`Home replaces saved priorities with advice after reconnect at ${width}px`, async ({
    page,
    context,
  }) => {
    await page.setViewportSize({ width, height: 850 });
    await mockApi(page, { homeWalk: true, homeWalkLocale: "en" });
    const deal = {
      ...homeWalkDeals.deals[0],
      id: "00000000-0000-4000-8000-000000000012",
      name: "Birch renewal",
    };
    const obligation = `deal:${deal.id}`;
    const why = "The buyer needs the final quantities before Friday.";
    const placeholder = "Check the latest activity.";
    let plan: HomeDeals["plan"] = {
      mode: "dated",
      as_of: homeWalkDeals.as_of,
      items: [
        { obligation, action: "check", why: placeholder, priority_only: true },
      ],
    };
    await page.route(/\/v1\/home\/deals(\?.*)?$/, (route) =>
      route.fulfill({ json: { ...homeWalkDeals, deals: [deal], plan } }),
    );
    await page.goto("/#/home");
    const lead = page.locator(".daily-front-lead");
    await expect(
      lead.getByRole("heading", { name: en["daily.review.saved"] }),
    ).toBeVisible();
    await expect(lead.getByRole("heading", { name: deal.name })).toBeVisible();
    await expect(lead).toContainText("Priorities from ");
    await expect(lead).not.toContainText(placeholder);
    await expect(lead).not.toContainText(en["daily.priority.suggestedByAi"]);
    await context.setOffline(true);
    plan = {
      mode: "personal",
      as_of: "2026-12-11T09:15:00Z",
      items: [{ obligation, action: "act", why }],
    };
    await context.setOffline(false);
    await expect(lead).toContainText(why);
    await expect(lead).toContainText(en["daily.priority.suggestedByAi"]);
    await expect(lead).not.toContainText(en["daily.review.saved"]);
  });
}
