import { expect, test } from "@playwright/test";
import { callDeals, mockCallHome } from "./homeoutcomes";
import { homeWalkDeals } from "./mockapi/home";

/**
 * A click on a Home row opens the Worklist drawer on that item (the click
 * dummy's open(id)). A deal that waits opens its read-only detail in the same
 * drawer. Focus returns to the control that was clicked.
 */

test.use({ locale: "en-US" });

const waiting = homeWalkDeals.deals.find((deal) => deal.state === "waiting");
if (!waiting) throw new Error("the walk fixture has no waiting deal");

test.beforeEach(async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
  await mockCallHome(page, { deals: [...callDeals, waiting] });
  await page.goto("/");
  await page.locator(".home-row").first().waitFor();
});

test("the main button of an Act now row opens the drawer on that deal, with its outcomes and no modal", async ({
  page,
}) => {
  const button = page.getByRole("button", { name: /^Call Felix/ });
  await button.click();
  const drawer = page.getByRole("dialog");
  await expect(drawer).toHaveCount(1);
  await expect(drawer.locator(".home-q[aria-current='true']")).toContainText(
    "Peltier audit",
  );
  await expect(
    drawer.getByRole("heading", { level: 2, name: "Peltier audit" }),
  ).toBeVisible();
  await expect(drawer.getByRole("region", { name: "Outcome" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(drawer).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("the title of a row opens the drawer on that deal", async ({ page }) => {
  const title = page.locator(".home-row-title", { hasText: "Ostra rollout" });
  await title.click();
  const drawer = page.getByRole("dialog");
  await expect(drawer.locator(".home-q[aria-current='true']")).toContainText(
    "Ostra rollout",
  );
  await page.keyboard.press("Escape");
  await expect(title).toBeFocused();
});

test("a waiting row shows its read-only detail in the drawer, with no action", async ({
  page,
}) => {
  const title = page.locator(".home-row-title", { hasText: waiting.name });
  await title.click();
  const drawer = page.getByRole("dialog");
  await expect(drawer).toHaveCount(1);
  const pane = drawer.locator(".home-focus");
  await expect(
    pane.getByRole("heading", { level: 2, name: waiting.name }),
  ).toBeVisible();
  await expect(pane).toContainText(waiting.sentence.text);
  await expect(drawer.locator(".home-q[aria-current='true']")).toHaveCount(0);
  await expect(
    pane.locator(".home-focus-body").getByRole("button", {
      name: /^(Call|Send|Done|Reached|Open|No answer)/,
    }),
  ).toHaveCount(0);
  await expect(pane.getByRole("region", { name: "Outcome" })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(drawer).toHaveCount(0);
  await expect(title).toBeFocused();
});
