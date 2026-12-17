import { expect, type Page, type TestInfo, test } from "@playwright/test";
import {
  expectDealsHeader,
  type HomeWalkAdapter,
  homeWalk,
  proposedDeals,
  shootDeals,
} from "./homewalk";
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

const inScope = new Set(["W3", "W23"]);

const queueOrder = [
  "Nordwind pilot",
  "Send the follow-up to Anna Weber",
  "Send the retrofit quote to Turbinenbau",
  "Kessler lenses",
  "Ostra rollout",
  "Peltier audit",
];

const desktop = { width: 1440, height: 900 };

const workThrough = (locale: HomeLocale) => say(locale, "home.workThrough");

async function openDrawer(page: Page, locale: HomeLocale) {
  await productAdapter.open(page, desktop);
  await page
    .getByRole("button", { name: workThrough(locale), exact: true })
    .click();
  const drawer = productAdapter.drawer(page);
  await expect(drawer).toBeInViewport();
  return drawer;
}

/**
 * The walk's W2 on the product. The reader owns all seven deals, and an owned
 * deal keeps the full row even while it waits. With nothing proposed, Open deal
 * fills it.
 */
async function dealsLook(page: Page, locale: HomeLocale, info: TestInfo) {
  const a = { ...productAdapter, words: walkWords(locale) };
  await expectDealsHeader(page, a);
  for (const title of proposedDeals) {
    const actions = a.rowActions(a.row(page, title));
    await expect(actions).toHaveCount(1);
    await expect(actions).not.toHaveText(say(locale, "deal.openDeal"));
  }
  await expect(a.section(page, "Deals").locator(".home-row-quiet")).toHaveCount(
    0,
  );
  for (const [id, title] of [
    ["w5", "Tavola kickoff"],
    ["w6", "Halden framework"],
    ["w7", "Castell renewal"],
  ]) {
    const actions = a.rowActions(a.row(page, title));
    await expect(actions).toHaveCount(1);
    await expect(actions).toHaveAccessibleName(
      say(locale, "home.row.verbFor", {
        verb: say(locale, "deal.openDeal"),
        title,
      }),
    );
    await expect(actions).toHaveAttribute("href", new RegExp(`${id}$`));
  }
  await shootDeals(page, a, info);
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
    await expect(detail).toContainText(say(locale, "home.state.act_now"));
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
    await productAdapter
      .queue(drawer)
      .filter({ hasText: "Peltier audit" })
      .click();
    const detail = productAdapter.detail(drawer);
    await expect(
      detail.getByRole("heading", { name: "Peltier audit" }),
    ).toBeVisible();
    await expect(detail).toContainText(say(locale, "home.state.suggested"));
    await expect(detail).toContainText(
      say(locale, "home.source.exchange", { name: "Felix Peltier" }),
    );
    await expect(
      detail.getByRole("link", { name: walkWords(locale).call("Felix") }),
    ).toHaveCount(1);
  },
  async W20(page, locale) {
    await productAdapter.open(page, desktop);
    await page
      .locator(".home-row")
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
    await expect(
      page.getByRole("button", { name: workThrough(locale), exact: true }),
    ).toBeVisible();
  },
  async W21(page, locale) {
    const opener = page.getByRole("button", {
      name: workThrough(locale),
      exact: true,
    });
    const drawer = await openDrawer(page, locale);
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
    test("W2 look: Deals: header, filters, one button on every row I own", async ({
      page,
    }, info) => {
      await dealsLook(page, locale, info);
    });
    for (const [id, run] of Object.entries(productSteps)) {
      const step = homeWalk.find((s) => s.id === id);
      test(`${id} ${step?.kind}: ${step?.title}`, async ({ page }) => {
        await run(page, locale);
      });
    }
  });
}
