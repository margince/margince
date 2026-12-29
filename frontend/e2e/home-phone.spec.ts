import { expect, type Page, test } from "@playwright/test";
import { manyDeals, mockCallHome } from "./homeoutcomes";

/**
 * Home on a phone (#14869): 390 x 844 with a touch screen.
 * The sections stack and nothing scrolls sideways.
 * The drawer is the whole screen, and the queue and the item are two steps.
 * The neighbouring outcomes are apart.
 */

test.use({
  locale: "en-US",
  viewport: { width: 390, height: 844 },
  hasTouch: true,
  isMobile: true,
});

const deals = manyDeals(14);

test.beforeEach(async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
  await mockCallHome(page, { deals });
  await page.goto("/");
  await page.locator(".daily-deal").first().waitFor();
});

const sideways = (page: Page) =>
  page.evaluate(
    () =>
      document.documentElement.scrollWidth -
      document.documentElement.clientWidth,
  );

test("the deals stack, their summary column follows, nothing scrolls sideways", async ({
  page,
}) => {
  await expect(page.locator(".daily-deals-side")).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  const main = await page.locator(".daily-deals-main").boundingBox();
  const rail = await page.locator(".daily-deals-side").boundingBox();
  expect(rail?.y).toBeGreaterThanOrEqual(
    (main?.y ?? 0) + (main?.height ?? 0) - 1,
  );
  expect(rail?.x).toBeLessThan(40);
});

test("the masthead stands in two rows of 44-pixel presses", async ({
  page,
}) => {
  test.skip(!!process.env.BASE_URL, "The review is a mock fixture.");
  await mockCallHome(page, {
    deals,
    review: {
      coverage: "complete",
      as_of: "2026-12-11T06:32:00Z",
      decisions: [],
    },
  });
  await page.reload();
  const head = page.locator(".daily-head");
  const weekly = head.getByRole("button", { name: "Weekly report" });
  const add = head.getByRole("button", { name: "Add task" });
  const refresh = head.getByRole("button", { name: /Refresh AI review$/ });
  for (const button of [weekly, add, refresh]) {
    await expect(button).toBeVisible();
    // The press reaches past the words, up and down, to its row's edges.
    const reached = await button.evaluate((el) => {
      const box = el.getBoundingClientRect();
      const middle = box.y + box.height / 2;
      return [-21, 21].map((off) =>
        el.contains(
          document.elementFromPoint(box.x + box.width / 2, middle + off),
        ),
      );
    });
    expect(reached).toEqual([true, true]);
  }
  const date = head.locator(".daily-dateline-row > span").first();
  const row = await date.boundingBox();
  const time = await refresh.boundingBox();
  expect(Math.abs((row?.y ?? 0) - (time?.y ?? 0))).toBeLessThan(8);
  expect(await sideways(page)).toBeLessThanOrEqual(0);

  await weekly.tap();
  await expect(page.locator("#brief-weekly")).toBeVisible();
  await head.getByRole("button", { name: "Today" }).tap();
  await expect(weekly).toBeVisible();
});

async function openDrawer(page: Page) {
  await page
    .getByRole("button", { name: "Open Worklist", exact: true })
    .first()
    .tap();
  const drawer = page.getByRole("dialog");
  await expect(drawer.locator(".home-queue .work-row").first()).toBeVisible();
  return drawer;
}

test("the drawer fills the screen and the queue and the item are two steps", async ({
  page,
}) => {
  const drawer = await openDrawer(page);
  const box = await drawer.boundingBox();
  expect(Math.round(box?.width ?? 0)).toBe(390);
  expect(box?.height).toBe(844);
  expect(await sideways(page)).toBeLessThanOrEqual(0);
  await expect(drawer.locator(".home-focus")).toBeHidden();
  await drawer.locator(".home-queue .work-row").nth(2).tap();
  await expect(drawer.locator(".home-queue")).toBeHidden();
  await expect(
    drawer.getByRole("heading", { level: 2, name: /Werk 3$/ }),
  ).toBeVisible();
  expect(await sideways(page)).toBeLessThanOrEqual(0);
});

test("Back keeps the selected row and the place in the queue", async ({
  page,
}) => {
  const drawer = await openDrawer(page);
  await drawer.getByRole("button", { name: /^Today\s*,/ }).tap();
  await drawer.getByRole("button", { name: /^Show \d+ more$/ }).tap();
  const queue = drawer.locator(".home-queue");
  await queue.evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  const before = await queue.evaluate((el) => el.scrollTop);
  expect(before).toBeGreaterThan(40);
  // A click in the page, so the test tool does not scroll the row into view
  // first and move the place this test is checking.
  await drawer
    .locator(".home-queue .work-row")
    .last()
    .evaluate((row) => (row as HTMLElement).click());
  await drawer.getByRole("button", { name: "Queue" }).tap();
  await expect(queue).toBeVisible();
  await expect(
    drawer.locator(".home-queue .work-row[aria-current='true']"),
  ).toContainText("Werk 14");
  await expect(
    drawer.locator(".home-queue .work-row[aria-current='true']"),
  ).toBeFocused();
  const after = await queue.evaluate((el) => el.scrollTop);
  expect(Math.abs(after - before)).toBeLessThan(2);
});

test("neighbouring outcomes are separated and each is a 36-pixel control", async ({
  page,
}) => {
  const drawer = await openDrawer(page);
  await drawer.locator(".home-queue .work-row").first().tap();
  const buttons = drawer.locator(".home-outcome-group [data-outcome]");
  await expect(buttons.first()).toBeVisible();
  const boxes = await buttons.evaluateAll((els) =>
    els.map((el) => {
      const r = el.getBoundingClientRect();
      return { x: r.x, y: r.y, w: r.width, h: r.height };
    }),
  );
  expect(boxes.length).toBeGreaterThan(3);
  for (const b of boxes) expect(b.h).toBeGreaterThanOrEqual(36);
  for (const [i, a] of boxes.entries()) {
    for (const b of boxes.slice(i + 1)) {
      const apartX = Math.max(b.x - (a.x + a.w), a.x - (b.x + b.w));
      const apartY = Math.max(b.y - (a.y + a.h), a.y - (b.y + b.h));
      expect(Math.max(apartX, apartY)).toBeGreaterThanOrEqual(4);
    }
  }
});
