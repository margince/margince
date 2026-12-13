import { type Page, test } from "@playwright/test";
import { type HomeWalkAdapter, homeWalk } from "./homewalk";
import { mockApi } from "./seed";

/**
 * The Home walk (#14857) against the product (#14862). The adapter maps the
 * walk's parts onto the real Home DOM and the mock API serves the dummy's seven
 * deals. Only the steps whose parts exist in this version run. The others wait
 * for the parts they need:
 *   W1, W5  the Leads section and the Numbers card
 *   W4      the buyer's quoted words in the read-only detail
 *   W6, W7, W8, W16, W20, W21, W23  the Worklist drawer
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
  queue: (drawer) => drawer.locator("li"),
  detail: (drawer) => drawer,
  outcomeGroup: (detail, label) => detail.getByRole("group", { name: label }),
  field: (detail, name) => detail.getByRole("textbox", { name, exact: true }),
  content: (page) => page.locator(".home-main"),
};

const inScope = new Set(["W2", "W3"]);

test.use({ locale: "en-US" });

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
});
