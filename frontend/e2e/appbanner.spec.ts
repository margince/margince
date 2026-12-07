import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test } from "@playwright/test";
import { type MockApiOptions, mockApi } from "./seed";

// The shell's standing advisories, in the built shell. Each one stands above
// the page in flow and meets the bar the page under it meets. Both widths are
// held, because the chrome above the content column changes at 390px.
// When a banner shows and what it says are unit tests beside each banner.

const BANNER = ".appbanner";

const WIDTHS = [
  { name: "desktop", size: { width: 1440, height: 900 } },
  { name: "390px", size: { width: 390, height: 844 } },
];

async function open(page: Page, route: string, options: MockApiOptions) {
  await mockApi(page, options);
  await page.goto(route);
  // The page itself, before the banner is measured against its heading.
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
}

// The link is the whole of what an advisory offers. It is read in the built
// bundle: visible, and pointing at the screen that resolves it.
async function expectWayOnward(page: Page, href: RegExp) {
  const link = page.locator(BANNER).getByRole("link");
  await expect(link).toBeVisible();
  await expect(link).toHaveAttribute("href", href);
}

test.describe("the reindex advisory", () => {
  for (const width of WIDTHS) {
    test(`is drawn once, above the page, at ${width.name}`, async ({
      page,
    }) => {
      await page.setViewportSize(width.size);
      await open(page, "#/settings/knowledge", {
        embedReindex: "needed",
      });

      // Once. It is mounted in the shell's content column rather than by a
      // screen, so a second copy would mean a screen had grown its own.
      await expect(page.locator(BANNER)).toHaveCount(1);
      await expectWayOnward(page, /#\/settings\/maintenance$/);
      // Above the page's own heading, in flow. The column reaches UP behind the
      // top bar (`.main:not(:has(> .appbanner)) > .scroll`, app/shell.css) and a
      // banner has to turn that off; if it did not, the heading would start
      // inside the banner standing over it.
      const banner = await page.locator(BANNER).boundingBox();
      const heading = await page
        .getByRole("heading", { level: 1 })
        .first()
        .boundingBox();
      expect(banner).not.toBeNull();
      expect(heading).not.toBeNull();
      if (!banner || !heading) {
        return;
      }
      expect(
        heading.y,
        "the page's own heading starts inside the advisory standing over it",
      ).toBeGreaterThanOrEqual(banner.y + banner.height);
    });
  }

  test("meets the same accessibility bar as the page it stands over", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, "#/settings/knowledge", {
      embedReindex: "needed",
    });
    // The page's heading paints before the banner's own read answers.
    await expect(page.locator(BANNER)).toBeVisible();

    // axe finds nothing to include if it runs before the banner is drawn.
    await expect(page.locator(BANNER)).toBeVisible();
    const results = await new AxeBuilder({ page })
      .include(BANNER)
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(
      results.violations.map((violation) => violation.id),
      "the advisory violates the bar every screen under it passes",
    ).toEqual([]);
  });
});

// A refused licence stands here and not on the rail's live line: it is still
// true in an hour, and the line is for what the agent is doing now.
test.describe("the licence advisory", () => {
  const ROUTE = "#/deals";

  for (const width of WIDTHS) {
    test(`is drawn once, above the page, at ${width.name}`, async ({
      page,
    }) => {
      await page.setViewportSize(width.size);
      await open(page, ROUTE, { license: "rejected" });

      await expect(page.locator(BANNER)).toHaveCount(1);
      await expectWayOnward(page, /#\/settings\/seats$/);
      const banner = await page.locator(BANNER).boundingBox();
      const heading = await page
        .getByRole("heading", { level: 1 })
        .first()
        .boundingBox();
      expect(banner).not.toBeNull();
      expect(heading).not.toBeNull();
      if (!banner || !heading) {
        return;
      }
      expect(
        heading.y,
        "the page's own heading starts inside the advisory standing over it",
      ).toBeGreaterThanOrEqual(banner.y + banner.height);
    });
  }

  // Chrome over the content card, and exactly as wide: neither edge steps in
  // from the card's, whatever the scrollbars reserve.
  test("spans the content card under it at desktop", async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, ROUTE, { license: "rejected" });

    const notice = await page.locator(`${BANNER} > *`).first().boundingBox();
    const card = await page.locator(".main > .scroll").boundingBox();
    expect(notice).not.toBeNull();
    expect(card).not.toBeNull();
    if (!notice || !card) {
      return;
    }
    expect(notice.x).toBeCloseTo(card.x, 0);
    expect(notice.x + notice.width).toBeCloseTo(card.x + card.width, 0);
  });

  for (const width of WIDTHS) {
    test(`meets the same accessibility bar as the page it stands over at ${width.name}`, async ({
      page,
    }) => {
      await page.setViewportSize(width.size);
      await open(page, ROUTE, { license: "rejected" });
      await expect(page.locator(BANNER)).toHaveCount(1);

      const results = await new AxeBuilder({ page })
        .include(BANNER)
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      expect(
        results.violations.map((violation) => violation.id),
        "the advisory violates the bar every screen under it passes",
      ).toEqual([]);
    });
  }
});
