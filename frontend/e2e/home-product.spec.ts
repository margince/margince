import { expect, type Page, test } from "@playwright/test";
import { type HomeWalkAdapter, homeWalk } from "./homewalk";
import {
  browserLocale,
  type HomeLocale,
  homeLocales,
  say,
  walkWords,
} from "./homewords";
import { mockApi } from "./seed";

/**
 * The Home walk (#14857) against the product (#14862), in English and German.
 * Labels come from the catalogs the screen reads (homewords.ts). Deal sentences
 * stay as the mock wrote them. Steps whose parts are missing wait for them:
 * W1, W5 (Numbers card), W4 (quoted words), W7, W15 (#14866), W9 to W14 and
 * W17 to W19. The day has no leads, so the queue has six rows.
 */

const exactly = (text: string) =>
  new RegExp(`^${text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`);

// Home is the Margince Daily front page. A deal is one `.daily-deal` row; other
// work keeps the Worklist's rows inside the section's folds.
const productAdapter: HomeWalkAdapter = {
  async open(page: Page, size) {
    await page.setViewportSize(size);
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/");
    await page.locator(".daily-deal").first().waitFor();
  },
  summary: (page) => page.locator(".daily-lead-title"),
  prepared: (page) => page.locator(".daily-front-note"),
  section: (page, name) =>
    page
      .locator(".daily-section")
      .filter({ has: page.getByRole("heading", { name, exact: true }) }),
  sectionMeta(page, name) {
    return this.section(page, name).locator(".daily-section-head");
  },
  rows: (section) =>
    section.locator(".daily-deal, .daily-lead-card, .home-row"),
  row: (page, title) =>
    page.locator(".daily-deal").filter({
      has: page.locator(".daily-deal-name", { hasText: exactly(title) }),
    }),
  rowActions: (row) => row.locator(".daily-deal-verbs .daily-arrow-link"),
  sentence: (row) => row.locator(".daily-deal-say"),
  openQuietRow: (row) =>
    row.locator(".daily-deal-name a, .daily-deal-name button").click(),
  railCard: (page, name) =>
    page
      .locator(".daily-deals-side > *")
      .filter({ has: page.getByRole("heading", { name, exact: true }) }),
  drawer: (page) => page.getByRole("dialog"),
  queue: (drawer) => drawer.locator(".home-queue .work-row"),
  detail: (drawer) => drawer.locator(".home-focus"),
  outcomeGroup: (detail, label) => detail.getByRole("group", { name: label }),
  field: (detail, name) => detail.getByRole("textbox", { name, exact: true }),
  content: (page) => page.locator(".daily").first(),
  // The story leads with Nordwind and says its reason, so its row stays silent.
  look: { deal: "Kessler lenses", serifNames: true },
};

// W2 and W3 walk the classic Deals filters, which the Daily front page has not.
const inScope = new Set(["W23"]);

const queueOrder = [
  "Nordwind pilot",
  "Kessler lenses",
  "Ostra rollout",
  "Peltier audit",
  "Send the follow-up to Anna Weber",
  "Send the retrofit quote to Turbinenbau",
];

const desktop = { width: 1440, height: 900 };

const workThrough = (locale: HomeLocale) => say(locale, "home.workThrough");

/** The first of the page's Open Worklist buttons; the lead and sections each carry one. */
const worklistButton = (page: Page, locale: HomeLocale) =>
  page.getByRole("button", { name: workThrough(locale), exact: true }).first();

/** Opens every fold of Other work, which starts folded. */
async function openFolds(page: Page) {
  const folds = page.locator(
    '#home-other .daily-fold-head[aria-expanded="false"]',
  );
  while ((await folds.count()) > 0) await folds.first().click();
}

const today = (
  drawer: ReturnType<typeof productAdapter.drawer>,
  locale: HomeLocale,
) =>
  drawer.getByRole("button", {
    name: new RegExp(`^${say(locale, "worklist.view.today")}\\s*,`),
  });

async function openDrawer(page: Page, locale: HomeLocale) {
  await productAdapter.open(page, desktop);
  await worklistButton(page, locale).click();
  const drawer = productAdapter.drawer(page);
  await expect(drawer).toBeInViewport();
  return drawer;
}

const productSteps: Record<
  string,
  (page: Page, locale: HomeLocale) => Promise<void>
> = {
  async W6(page, locale) {
    const drawer = await openDrawer(page, locale);
    for (const [name, count] of [
      [say(locale, "worklist.view.today"), 6],
      [say(locale, "worklist.view.decisions"), 1],
      [say(locale, "worklist.view.system"), 1],
    ] as const) {
      await expect(
        drawer.getByRole("button", {
          name: new RegExp(`^${name}\\s*,\\s*${count}$`),
        }),
      ).toBeVisible();
    }
    await expect(productAdapter.queue(drawer)).toHaveCount(5);
    await today(drawer, locale).click();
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
  async W8(page, locale) {
    const drawer = await openDrawer(page, locale);
    const detail = productAdapter.detail(drawer);
    await expect(
      detail.getByRole("heading", { name: "Nordwind pilot" }),
    ).toBeVisible();
    await expect(detail).toContainText(
      say(locale, "home.due.buyer", {
        name: "Mira",
        when: say(locale, "home.due.before", { when: "11:00" }),
      }),
    );
    await expect(detail).toContainText(
      "Mira Vogel asked for a call before 11:00.",
    );
    await expect(detail).toContainText(
      say(locale, "home.source.request", { name: "Mira Vogel" }),
    );
    await expect(detail).toContainText("08:40");
    await expect(
      detail.getByRole("link", { name: walkWords(locale).call("Mira") }),
    ).toHaveCount(1);
  },
  async W16(page, locale) {
    const drawer = await openDrawer(page, locale);
    await today(drawer, locale).click();
    await productAdapter
      .queue(drawer)
      .filter({ hasText: "Peltier audit" })
      .click();
    const detail = productAdapter.detail(drawer);
    await expect(
      detail.getByRole("heading", { name: "Peltier audit" }),
    ).toBeVisible();
    await expect(detail).toContainText(say(locale, "voiceKind.suggestion"));
    await expect(detail).toContainText(
      say(locale, "home.source.exchange", { name: "Felix Peltier" }),
    );
    await expect(
      detail.getByRole("link", { name: walkWords(locale).call("Felix") }),
    ).toHaveCount(1);
  },
  async W20(page, locale) {
    await productAdapter.open(page, desktop);
    await openFolds(page);
    await page
      .locator("#home-other .home-row")
      .filter({ hasText: "Send the follow-up to Anna Weber" })
      .getByText(say(locale, "home.other.review"), { exact: true })
      .click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page
      .getByRole("button", {
        name: say(locale, "home.other.showSystem"),
        exact: true,
      })
      .click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(worklistButton(page, locale)).toBeVisible();
  },
  async W21(page, locale) {
    const opener = worklistButton(page, locale);
    const drawer = await openDrawer(page, locale);
    const detail = productAdapter.detail(drawer);
    // A task about a record is headed by the record and says its title below.
    const shows = (title: string) =>
      expect(detail.getByText(title).first()).toBeVisible();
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

for (const locale of homeLocales) {
  test.describe(`Home product walk, ${locale}`, () => {
    test.use({ locale: browserLocale[locale] });
    const adapter: HomeWalkAdapter = {
      ...productAdapter,
      words: walkWords(locale),
    };

    test.beforeEach(async ({ page }) => {
      test.skip(
        Boolean(process.env.BASE_URL),
        "The Home walk reads fixture deals that only the isolated mock API serves.",
      );
      await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
      await mockApi(page, { homeWalk: true, homeWalkLocale: locale });
    });
    for (const step of homeWalk.filter((s) => inScope.has(s.id))) {
      test(`${step.id} ${step.kind}: ${step.title}`, async ({ page }, info) => {
        await step.run(page, adapter, info);
      });
    }
    for (const [id, run] of Object.entries(productSteps)) {
      const step = homeWalk.find((s) => s.id === id);
      test(`${id} ${step?.kind}: ${step?.title}`, async ({ page }) => {
        await run(page, locale);
      });
    }
  });
}
