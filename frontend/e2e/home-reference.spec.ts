import { type Page, test } from "@playwright/test";
import { type HomeWalkAdapter, homeWalk } from "./homewalk";

/**
 * The Home walk (#14857) against the click dummy in e2e/reference. The dummy is
 * a file with no server, so this spec opens it by its file URL and needs
 * neither the preview build nor the mock API. It blocks the font host: the
 * dummy loads its fonts from a third party, the product never does, and no
 * assertion depends on them.
 *
 * A product run of the same steps supplies its own adapter (#14862).
 */

const reference = new URL("./reference/home-reference.html", import.meta.url);

const exactly = (text: string) =>
  new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`);

const dummyAdapter: HomeWalkAdapter = {
  async open(page: Page, size) {
    await page.route(/fonts\.(googleapis|gstatic)\.com/, (route) =>
      route.abort(),
    );
    await page.setViewportSize(size);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto(reference.href);
    await page.locator("#deals header").waitFor();
  },
  summary: (page) => page.locator("#sum"),
  prepared: (page) => page.locator(".head .t-meta"),
  section: (page, name) =>
    page
      .locator("section.card")
      .filter({ has: page.getByRole("heading", { name, exact: true }) }),
  sectionMeta(page, name) {
    return this.section(page, name).locator(":scope > header .t-meta");
  },
  rows: (section) => section.locator(".rows > .row"),
  row: (page, title) =>
    page
      .locator(".row")
      .filter({ has: page.locator(".l1 b", { hasText: exactly(title) }) }),
  rowActions: (row) => row.locator(".act button, .amt button"),
  sentence: (row) =>
    row.locator(":scope:not(.quiet) .l2, :scope.quiet .l1 > span"),
  openQuietRow: (row) => row.locator(".ttl").click(),
  railCard: (page, name) =>
    page
      .locator(".rail .card")
      .filter({ has: page.getByRole("heading", { name, exact: true }) }),
  drawer: (page) => page.locator("#drawer"),
  queue: (drawer) => drawer.locator(".queue .q"),
  detail: (drawer) => drawer.locator(".focus"),
  outcomeGroup: (detail, label) =>
    detail
      .locator(".out")
      .filter({ has: detail.page().getByText(label, { exact: true }) }),
  field: (detail, name) => detail.getByRole("textbox", { name, exact: true }),
  content: (page) => page.locator(".sheet"),
};

test.describe("Home reference walk", () => {
  for (const step of homeWalk) {
    test(`${step.id} ${step.kind}: ${step.title}`, async ({ page }, info) => {
      await step.run(page, dummyAdapter, info);
    });
  }
});
