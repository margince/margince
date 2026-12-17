import { expect, test } from "@playwright/test";
import type { HomeDealRow } from "../src/lib/homedeals";
import { callDeals, mockCallHome, type TaskFixture } from "./homeoutcomes";
import { homeWalkDeals } from "./mockapi/home";

/**
 * A click on a Home row opens the Worklist drawer on that item (the click
 * dummy's open(id)). A deal that waits opens its preview in the same
 * drawer. Focus returns to the control that was clicked.
 */

test.use({ locale: "en-US" });
test.skip(
  Boolean(process.env.BASE_URL),
  "Home's rows come from the mock API's fixture.",
);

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

test("a waiting deal opens beside the queue without displacing an action", async ({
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
  await expect(
    drawer.locator(".home-q", { hasText: waiting.name }),
  ).toHaveCount(0);
  await expect(drawer.locator(".home-q[aria-current='true']")).toHaveCount(0);
  await expect(pane.getByRole("link", { name: "Open deal" })).toHaveAttribute(
    "href",
    new RegExp(waiting.id),
  );
  await expect(
    pane.locator(".home-focus-body").getByRole("button", {
      name: /^(Call|Send|Done|Reached|No answer)/,
    }),
  ).toHaveCount(0);
  await expect(pane.getByRole("region", { name: "Outcome" })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(drawer).toHaveCount(0);
  await expect(title).toBeFocused();
});

const tasks: readonly TaskFixture[] = [
  { id: "task-row-1", title: "Send the signing copy" },
  { id: "task-deal-1", title: "Prepare the Kessler discount", onDeal: true },
];

test.describe("a task", () => {
  const withTask = {
    ...callDeals[1],
    action: {
      kind: "open_task" as const,
      label: { verb: "Open task" },
      task_id: "task-deal-1",
    },
  };

  test.beforeEach(async ({ page }) => {
    await mockCallHome(page, { deals: [callDeals[0], withTask], tasks });
  });

  const taskView = (page: import("@playwright/test").Page, title: string) =>
    page
      .getByRole("dialog")
      .locator(".home-task")
      .getByRole("heading", { level: 2, name: title });

  test("a task row opens the drawer on the task, with no second dialog, and Esc returns focus", async ({
    page,
  }) => {
    await page.goto("/");
    await page.locator(".home-row").first().waitFor();
    const title = page.locator(".home-row-title", {
      hasText: "Send the signing copy",
    });
    await title.click();
    await expect(page.getByRole("dialog")).toHaveCount(1);
    await expect(taskView(page, "Send the signing copy")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(title).toBeFocused();
  });

  test("a deal row whose action is open task opens the drawer on that task", async ({
    page,
  }) => {
    await page.goto("/");
    await page.locator(".home-row").first().waitFor();
    const button = page.getByRole("button", { name: /^Open task/ });
    await button.click();
    await expect(page.getByRole("dialog")).toHaveCount(1);
    await expect(taskView(page, "Prepare the Kessler discount")).toBeVisible();
    await expect(
      page.getByRole("dialog").locator(".home-q[aria-current='true']"),
    ).toHaveCount(0);
    await page.keyboard.press("Escape");
    await expect(button).toBeFocused();
  });

  test("the task link in the address, as a reminder opens it, shows the task in the drawer", async ({
    page,
  }) => {
    await page.goto("/#/home?task=task-deal-1");
    await expect(taskView(page, "Prepare the Kessler discount")).toBeVisible();
    await expect(page.getByRole("dialog")).toHaveCount(1);
    expect(page.url()).not.toContain("task=");
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("a task link followed while the drawer is open shows that task", async ({
    page,
  }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "Open Worklist" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(1);
    await expect(taskView(page, "Prepare the Kessler discount")).toHaveCount(0);
    await page.evaluate(() => {
      location.hash = "#/home?queue=1&task=task-deal-1";
    });
    await expect(taskView(page, "Prepare the Kessler discount")).toBeVisible();
    await expect(page.getByRole("dialog")).toHaveCount(1);
    expect(page.url()).not.toContain("task=");
    expect(page.url()).not.toContain("queue_item");
  });

  test("Done puts the task away and Undo puts it back", async ({ page }) => {
    const fake = await mockCallHome(page, {
      deals: [callDeals[0]],
      tasks: [tasks[0]],
    });
    await page.goto("/");
    await page.locator(".home-row").first().waitFor();
    await page
      .locator(".home-row-title", { hasText: "Send the signing copy" })
      .click();
    const view = page.getByRole("dialog").locator(".home-task");
    await view.getByRole("button", { name: /^Done/ }).click();
    await expect.poll(() => fake.taskWrites).toEqual([true]);
    await page.getByRole("button", { name: "Undo", exact: true }).click();
    await expect.poll(() => fake.taskWrites).toEqual([true, false]);
    await page.keyboard.press("Escape");
    await expect(
      page.locator(".home-row-title", { hasText: "Send the signing copy" }),
    ).toBeVisible();
  });
});

test("a short waiting reason on a colleague's deal shares the title line when the panel has space", async ({
  page,
}) => {
  const shared: HomeDealRow = {
    ...waiting,
    id: "shared-waiting",
    name: "Halden",
    reader_role: "account_owner",
    colleague: { answering: { id: "u-team", name: "Robin Adler" } },
  };
  await mockCallHome(page, { deals: [...callDeals, shared] });
  await page.goto("/");
  for (const width of [1360, 1361, 1920]) {
    await page.setViewportSize({ width, height: 900 });
    const row = page
      .locator(".home-row-quiet")
      .filter({ hasText: shared.name });
    const title = row.locator(".home-row-title");
    const sentence = row.locator(".home-row-say-inline");
    await expect(sentence).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    const a = await title.boundingBox();
    const b = await sentence.boundingBox();
    if (!a || !b) throw new Error("Missing waiting row");
    expect(b.y).toBeLessThan(a.y + a.height);
    expect(b.x).toBeGreaterThanOrEqual(a.x + a.width - 1);
  }
});
