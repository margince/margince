import { expect, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { mockApi } from "./seed";

/**
 * The lead surface in the built app (ADR-0118, ADR-0119). The list names the
 * owner and opens the LEAD's own page, never the contact's. The board fits its
 * window. German chrome, as the app renders it.
 */

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

test("AC-leads-list: a row names its owner and opens the lead's own page", async ({
  page,
}) => {
  await page.goto("/#/leads");
  // The list opens on Mine, which holds only the reader's own leads and so
  // names no owner.
  await page
    .getByRole("button", { name: de["list.viewAll"], exact: true })
    .click();
  const row = page.getByRole("row", { name: /Jonas Petersen/ });
  await expect(row).toBeVisible();
  // The owner column answers "whose lead is this" — the same column the
  // contacts and company lists carry, never "typed by a person".
  await expect(row).toContainText("Lena Fischer");
  // The link's name leads with the monogram the chip prints (WCAG 2.5.3).
  await row.getByRole("link", { name: /^JP\s*Jonas Petersen/ }).click();
  await expect(page).toHaveURL(/#\/leads\/l-1$/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Jonas Petersen" }),
  ).toBeVisible();
});

test("AC-leads-board-fits: every stage of the board shows in a 1440px window", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/#/leads?view=board");
  const board = page.locator(".board");
  const disqualified = page.locator('[data-stage="disqualified"]');
  await expect(disqualified).toBeVisible();
  // The two terminal stages fold to a turned head, so the three open stages
  // and both folds fit without scrolling the board sideways.
  const fits = () =>
    board.evaluate((node) => node.scrollWidth <= node.clientWidth);
  expect(await fits()).toBe(true);
  // Opened, a fold is a whole stage and the board brings it into view.
  await disqualified.locator(".board-col-head").click();
  await expect(disqualified).toHaveAttribute("class", /^board-col$/);
  await expect(disqualified).toBeInViewport({ ratio: 1 });
});
