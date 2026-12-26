// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { en } from "../src/i18n/en";
import { vi } from "../src/i18n/vi";
import type { HomeDealRow } from "../src/lib/homedeals";
import { homeWalkDeals } from "./mockapi/home";
import { mockApi } from "./seed";

const shared: HomeDealRow = {
  ...homeWalkDeals.deals[0],
  id: "shared-task",
  name: "Internationaler Rahmenvertrag für die Lieferung von Ersatzteilen",
  reader_role: "account_owner",
  counts_for_today: false,
  action: undefined,
  new_since_brief: false,
  mail_coverage_partial: true,
  source: {
    kind: "task",
    activity_kind: "task",
    task_title: "Check delivery dates",
    task_assignee: "Sam May",
    at: "2026-09-15T09:00:00Z",
  },
  colleague: { answering: { id: "u-team", name: "Robin Adler" } },
  due: { owner: "seller", at: "2026-12-03T12:00:00Z", has_time: false },
};

for (const locale of ["en", "de", "vi"] as const) {
  test(`Account deadlines remain separate from my actions in ${locale}`, async ({
    page,
  }) => {
    const words = { en, de, vi }[locale];
    const excerpt = "Wir melden uns nach dem Beschaffungstermin nächste Woche.";
    const held: HomeDealRow = {
      ...homeWalkDeals.deals[0],
      id: "waiting",
      name: "Procurement review",
      state: "waiting",
      action: undefined,
      due: undefined,
      counts_for_today: false,
      new_since_brief: false,
      sentence: {
        made_by: "rule",
        made_at: "2026-09-01T08:00:00Z",
        text: "Last exchange",
      },
      source: {
        kind: "exchange",
        activity_kind: "email",
        at: "2026-08-31T09:00:00Z",
        email_excerpt: excerpt,
        party: { id: "buyer", name: "Ari Chan" },
      },
    };
    const failed: HomeDealRow = {
      ...held,
      id: "failed",
      name: "Proposal",
      sentence: { ...held.sentence, text: "The email bounced." },
      source: {
        kind: "exchange",
        activity_kind: "email",
        at: "2026-08-31T11:00:00Z",
        delivery_issue: "bounced",
      },
    };
    await mockApi(page, { homeWalk: true, homeWalkLocale: locale });
    await page.route(/\/v1\/home\/deals(\?.*)?$/, (route) =>
      route.fulfill({
        json: {
          ...homeWalkDeals,
          deals: [homeWalkDeals.deals[0], shared, held, failed],
          header: { ...homeWalkDeals.header, open_deals: 4 },
          other_work: [],
          leads: { rows: [] },
          counts: {
            ...homeWalkDeals.counts,
            deals_need_you: 1,
            work_through: 1,
            other_things: 0,
            leads_need_you: 0,
            suggested: 0,
            open_deals: 4,
          },
        },
      }),
    );
    await page.goto("/");
    const group = (name: "mine" | "other") =>
      page.locator(`.daily-deal-list[data-group="${name}"]`);
    const others = group("other");
    const mine = group("mine");
    // The other deals at the reader's companies wait behind their count.
    await page
      .getByRole("button", {
        name: words["daily.deals.othersCount_one"].replace("{count}", "1"),
      })
      .click();
    // Where each deal came from, and who did what, are behind its details.
    await page
      .getByRole("button", { name: words["daily.deals.allDetails"] })
      .click();
    for (const width of [1920, 1361, 1360, 1024, 390]) {
      await page.setViewportSize({ width, height: 900 });
      await expect(
        mine.getByText(homeWalkDeals.deals[0].name, { exact: true }),
      ).toBeVisible();
      await expect(mine.getByText(excerpt, { exact: false })).toBeVisible();
      await expect(
        mine.getByText(words["home.state.failedDelivery"]),
      ).toBeVisible();
      await expect(mine).toContainText("Ari Chan");
      await expect(mine).not.toContainText(held.sentence.text);
      await expect(others.getByText("Check delivery dates")).toBeVisible();
      await expect(others).toContainText("Robin Adler");
      await expect(others).toContainText("Sam May");
      await expect(others).not.toContainText(words["home.state.act_now"]);
      await expect(others).not.toContainText(
        words["home.due.seller"].split("{")[0],
      );
      await expect(
        others.getByRole("link", { name: shared.name }),
      ).toBeVisible();
      if (width > 720) {
        const amount = others.locator(".daily-deal-amount");
        const inset = await amount.evaluate((el) => {
          const row = el.closest(".daily-deal");
          if (!row) throw new Error("Missing deal row");
          return (
            row.getBoundingClientRect().right - el.getBoundingClientRect().right
          );
        });
        expect(inset).toBeLessThan(48);
      }
      expect(
        await others.evaluate((el) => el.scrollWidth - el.clientWidth),
      ).toBeLessThanOrEqual(1);
    }
  });
}
