import { expect, type Page, test } from "@playwright/test";
import { type HomeWalkAdapter, homeWalk } from "./homewalk";
import { mockApi } from "./seed";

/**
 * The Home walk (#14857) against the product (#14862). The adapter maps the
 * walk's parts onto the real Home DOM and the mock API serves the dummy's seven
 * deals. Only the steps whose parts exist in this version run. The others wait
 * for the parts they need:
 *   W1, W5  the Leads section and the Numbers card
 *   W4      the buyer's quoted words in the read-only detail
 *   W7, W15  the lead's reply and the calls in the lead's panel (#14866)
 *   W9 to W14, W17 to W19  the actions inside the panel
 *
 * The drawer steps W6, W8, W16, W20 and W21 run here with the product's own
 * data. The day has no leads, so the queue has six rows. The panel holds no
 * Outcome group, quoted words or phone number yet. W23 runs as written.
 */

const exactly = (text: string) =>
  new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`);

const productAdapter: HomeWalkAdapter = {
  async open(page: Page, size) {
    await page.setViewportSize(size);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    await page.locator(".home-row").first().waitFor();
  },
  summary: (page) => page.locator("#brief-today"),
  prepared: (page) => page.locator(".home-meta"),
  section: (page, name) =>
    page
      .locator(".panel")
      .filter({ has: page.getByRole("heading", { name, exact: true }) }),
  sectionMeta(page, name) {
    return this.section(page, name).locator(".home-section-meta");
  },
  rows: (section) => section.locator(".home-row"),
  row: (page, title) =>
    page.locator(".home-row").filter({
      has: page.locator(".home-row-title", { hasText: exactly(title) }),
    }),
  rowActions: (row) => row.locator(".home-row-action .btn"),
  sentence: (row) => row.locator(".home-row-say"),
  openQuietRow: (row) => row.locator(".home-row-title").click(),
  railCard: (page, name) =>
    page
      .locator(".home-rail .panel")
      .filter({ has: page.getByRole("heading", { name, exact: true }) }),
  drawer: (page) => page.getByRole("dialog"),
  queue: (drawer) => drawer.locator(".home-queue > li"),
  detail: (drawer) => drawer.locator(".home-focus"),
  outcomeGroup: (detail, label) => detail.getByRole("group", { name: label }),
  field: (detail, name) => detail.getByRole("textbox", { name, exact: true }),
  content: (page) => page.locator(".home-main"),
};

const inScope = new Set(["W2", "W3", "W23"]);

test.use({ locale: "en-US" });

const queueOrder = [
  "Nordwind pilot",
  "Send the follow-up to Anna Weber",
  "Send the retrofit quote to Turbinenbau",
  "Kessler lenses",
  "Ostra rollout",
  "Peltier audit",
];

const desktop = { width: 1440, height: 900 };

async function openDrawer(page: Page) {
  await productAdapter.open(page, desktop);
  await page
    .getByRole("button", { name: "Work through 6", exact: true })
    .click();
  const drawer = productAdapter.drawer(page);
  await expect(drawer).toBeInViewport();
  return drawer;
}

const productSteps: Record<string, (page: Page) => Promise<void>> = {
  async W6(page) {
    const drawer = await openDrawer(page);
    for (const [name, count] of [
      ["Today", 6],
      ["Decisions", 1],
      ["System", 1],
    ] as const) {
      await expect(
        drawer.getByRole("button", {
          name: new RegExp(`^${name}\\s*,\\s*${count}$`),
        }),
      ).toBeVisible();
    }
    const queue = productAdapter.queue(drawer);
    await expect(queue).toHaveCount(queueOrder.length);
    for (const [i, title] of queueOrder.entries()) {
      await expect(queue.nth(i)).toContainText(title);
    }
    for (const title of [
      "Castell renewal",
      "Halden framework",
      "Tavola kickoff",
    ]) {
      await expect(queue.filter({ hasText: title })).toHaveCount(0);
    }
    await expect(queue.first()).toContainText("11:00");
    await expect(queue.first()).not.toContainText("€");
  },
  async W8(page) {
    const drawer = await openDrawer(page);
    const detail = productAdapter.detail(drawer);
    await expect(
      detail.getByRole("heading", { name: "Nordwind pilot" }),
    ).toBeVisible();
    await expect(detail).toContainText("Act now");
    await expect(detail).toContainText("Mira asked: before 11:00");
    await expect(detail).toContainText(
      "Mira Vogel asked for a call before 11:00.",
    );
    await expect(detail).toContainText("Request from Mira Vogel · today 08:40");
    await expect(detail.getByRole("link", { name: /^Call Mira/ })).toHaveCount(
      1,
    );
  },
  async W16(page) {
    const drawer = await openDrawer(page);
    await productAdapter
      .queue(drawer)
      .filter({ hasText: "Peltier audit" })
      .click();
    const detail = productAdapter.detail(drawer);
    await expect(
      detail.getByRole("heading", { name: "Peltier audit" }),
    ).toBeVisible();
    await expect(detail).toContainText("Suggested");
    await expect(detail).toContainText("Exchange with Felix Peltier");
    await expect(detail.getByRole("link", { name: /^Call Felix/ })).toHaveCount(
      1,
    );
  },
  async W20(page) {
    await productAdapter.open(page, desktop);
    await page
      .locator(".home-row")
      .filter({ hasText: "Send the follow-up to Anna Weber" })
      .getByText("Review", { exact: true })
      .click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.getByRole("button", { name: "Show", exact: true }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Work through 6", exact: true }),
    ).toBeVisible();
  },
  async W21(page) {
    const opener = page.getByRole("button", {
      name: "Work through 6",
      exact: true,
    });
    const drawer = await openDrawer(page);
    const detail = productAdapter.detail(drawer);
    const shows = (title: string) =>
      expect(detail.getByRole("heading", { name: title })).toBeVisible();
    await shows("Nordwind pilot");
    await page.keyboard.press("ArrowDown");
    await shows("Send the follow-up to Anna Weber");
    await page.keyboard.press("ArrowDown");
    await shows("Send the retrofit quote to Turbinenbau");
    await page.keyboard.press("ArrowUp");
    await shows("Send the follow-up to Anna Weber");
    await page.keyboard.press("Escape");
    await expect(drawer).not.toBeInViewport();
    await expect(opener).toBeFocused();
  },
};

test.describe("Home product walk", () => {
  test.beforeEach(async ({ page }) => {
    await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
    await mockApi(page, { homeWalk: true });
  });
  for (const step of homeWalk.filter((s) => inScope.has(s.id))) {
    test(`${step.id} ${step.kind}: ${step.title}`, async ({ page }, info) => {
      await step.run(page, productAdapter, info);
    });
  }
  for (const [id, run] of Object.entries(productSteps)) {
    const step = homeWalk.find((s) => s.id === id);
    test(`${id} ${step?.kind}: ${step?.title}`, async ({ page }) => {
      await run(page);
    });
  }
});
