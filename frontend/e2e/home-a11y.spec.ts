import { expect, type Page, test } from "@playwright/test";
import { manyDeals, mockCallHome, scoredLeads } from "./homeoutcomes";
import { homeWalkDeals } from "./mockapi/home";

/**
 * Home for the keyboard, a screen reader, reduced motion and enlarged text
 * (#14869).
 * The score marks, the index line, the drawer's focus and the 200% text stories
 * are checked in a real browser.
 * Each depends on layout or on where focus lands.
 */

test.use({ locale: "en-US" });
test.skip(
  Boolean(process.env.BASE_URL),
  "Home's rows come from the mock API's fixture.",
);

test.beforeEach(async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
});

const opener = (page: Page, count: number) =>
  page.getByRole("button", { name: `Work through ${count}`, exact: true });

test("the score mark is named in the drawer", async ({ page }) => {
  await mockCallHome(page, { deals: [], leads: scoredLeads });
  await page.goto("/");
  await page.locator(".sheet-story").first().waitFor();
  await opener(page, 3).focus();
  await page.keyboard.press("Enter");
  const drawer = page.getByRole("dialog");
  await expect(drawer.getByRole("img", { name: "Hot" })).toBeVisible();
});

test("opening the drawer moves focus into it and keeps it there, and closing returns it to the opener", async ({
  page,
}) => {
  await mockCallHome(page);
  await page.goto("/");
  const button = opener(page, 6);
  await button.focus();
  await page.keyboard.press("Enter");
  const drawer = page.getByRole("dialog");
  await expect(drawer.locator(".home-q").first()).toBeVisible();
  const inside = () =>
    page.evaluate(() =>
      Boolean(document.activeElement?.closest('[role="dialog"]')),
    );
  expect(await inside()).toBe(true);
  for (let presses = 0; presses < 40; presses++) {
    await page.keyboard.press("Tab");
    expect(await inside()).toBe(true);
  }
  for (let presses = 0; presses < 40; presses++) {
    await page.keyboard.press("Shift+Tab");
    expect(await inside()).toBe(true);
  }
  await page.keyboard.press("Escape");
  await expect(drawer).toHaveCount(0);
  await expect(button).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(drawer.locator(".home-q").first()).toBeVisible();
  await drawer.getByRole("button", { name: /^Close/ }).press("Enter");
  await expect(drawer).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("the arrow keys act in the drawer and do nothing on Home behind it", async ({
  page,
}) => {
  await mockCallHome(page);
  await page.goto("/");
  await page.locator(".sheet-story").first().waitFor();
  const before = await page.evaluate(() => location.hash);
  await page.locator(".sheet-story-headline button").first().focus();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowUp");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(await page.evaluate(() => location.hash)).toBe(before);
  await opener(page, 6).press("Enter");
  const selected = page.locator(".home-q[aria-current='true']");
  await expect(selected).toContainText("Nordwind pilot");
  await page.keyboard.press("ArrowDown");
  await expect(selected).toContainText("Kessler lenses");
});

test("the index line opens the Worklist by keyboard on the first deal of a state", async ({
  page,
}) => {
  await mockCallHome(page);
  await page.goto("/");
  await page.locator(".sheet-story").first().waitFor();
  const index = page.getByRole("list", { name: "Deals by state", exact: true });
  await index.getByRole("button", { name: /^Act now/ }).press("Enter");
  await expect(page.locator(".home-q[aria-current='true']")).toBeVisible();
});

test("the drawer's fades are still under reduced motion and move without it", async ({
  page,
}) => {
  await mockCallHome(page);
  await page.goto("/");
  await page.locator(".sheet-story").first().waitFor();
  await page.emulateMedia({ reducedMotion: "reduce" });
  await opener(page, 6).press("Enter");
  const drawer = page.getByRole("dialog");
  await expect(drawer.locator(".home-q").first()).toBeVisible();
  const moving = () =>
    page.evaluate(() =>
      document
        .getAnimations()
        .filter((a) => a.playState === "running")
        .map((a) =>
          a.effect instanceof KeyframeEffect
            ? `${a.effect.target?.className}`
            : "",
        ),
    );
  expect(await moving()).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(drawer).toHaveCount(0);
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await opener(page, 6).press("Enter");
  const arrived = await page.evaluate(() =>
    document.getAnimations().some((a) => a.playState === "running"),
  );
  expect(arrived).toBe(true);
});

/** Whether `inner` is cut off by an ancestor or by its own box. */
const clipped = (page: Page, selector: string) =>
  page.locator(selector).evaluateAll((els) =>
    els
      .filter((el) => el.checkVisibility())
      .filter((el) => {
        const own = el as HTMLElement;
        const cut =
          own.scrollHeight > own.clientHeight + 1 ||
          own.scrollWidth > own.clientWidth + 1;
        const style = getComputedStyle(own);
        return (
          cut &&
          (style.overflow !== "visible" || style.textOverflow === "ellipsis")
        );
      })
      .map((el) => el.textContent?.slice(0, 40)),
  );

test("at 200% text the stories stay distinct, on Home and in the queue", async ({
  page,
}) => {
  await mockCallHome(page, { deals: manyDeals(5) });
  await page.goto("/");
  await page.locator(".sheet-story").first().waitFor();
  await page.evaluate(() => {
    document.documentElement.style.fontSize = "200%";
  });
  expect(
    await page.evaluate(
      () =>
        document.documentElement.scrollWidth -
        document.documentElement.clientWidth,
    ),
  ).toBeLessThanOrEqual(0);
  expect(
    await clipped(page, ".sheet-story-headline, .sheet-story-kicker"),
  ).toEqual([]);
  // The part that tells two stories apart is the end of the name: it is on screen.
  const rows = page.locator(".sheet-story").filter({ hasText: /Werk\s\d/ });
  await expect(rows).toHaveCount(5);
  const count = await rows.count();
  for (let at = 0; at < count; at++) {
    const row = rows.nth(at);
    const title = row.locator(".sheet-story-headline");
    await expect(title).toBeVisible();
    await expect(title).toContainText(`Werk ${at + 1}`);
    const inView = await title.evaluate((el) => {
      const range = document.createRange();
      range.selectNodeContents(el);
      const last = [...range.getClientRects()].at(-1);
      const row = el.closest(".sheet-story")?.getBoundingClientRect();
      return Boolean(
        last &&
          row &&
          last.bottom <= row.bottom + 1 &&
          last.right <= row.right + 1,
      );
    });
    expect(inView).toBe(true);
  }
  const edges = await page
    .locator('.sheet-run[data-column="centre"] .sheet-story')
    .evaluateAll((els) =>
      els.map((el) => {
        const r = el.getBoundingClientRect();
        return { top: r.top, bottom: r.bottom };
      }),
    );
  for (const [at, edge] of edges.entries()) {
    const next = edges[at + 1];
    if (next) expect(edge.bottom).toBeLessThanOrEqual(next.top + 1);
  }
  await opener(page, 5).press("Enter");
  const queue = page.locator(".home-q");
  await expect(queue.first()).toBeVisible();
  expect(await clipped(page, ".home-q b, .home-q-about")).toEqual([]);
  for (let at = 0; at < 5; at++) {
    await expect(queue.nth(at)).toContainText(`Werk ${at + 1}`);
  }
});

test("on a desktop the panel shows the buyer's number as text beside the call control", async ({
  page,
}) => {
  await mockCallHome(page);
  await page.goto("/");
  await opener(page, 6).press("Enter");
  const panel = page.locator(".home-focus-call");
  await expect(panel.getByRole("link", { name: /^Call Mira/ })).toBeVisible();
  const number = panel.getByText("+49 30 1234567");
  await expect(number).toBeVisible();
  await expect(number).toHaveCSS("user-select", "text");
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });
  test("the panel leaves the number out and keeps the call control", async ({
    page,
  }) => {
    await mockCallHome(page);
    await page.goto("/");
    await page
      .locator(".home-workthrough")
      .getByRole("button", { name: /^Work through/ })
      .tap();
    await page.locator(".home-q").first().tap();
    const panel = page.locator(".home-focus-call");
    await expect(panel.getByRole("link", { name: /^Call Mira/ })).toBeVisible();
    await expect(panel.getByText("+49 30 1234567")).toBeHidden();
  });
  test("Home leaves the number out too", async ({ page }) => {
    await mockCallHome(page, { leads: scoredLeads });
    await page.goto("/");
    await expect(page.getByText("+49 30 1234567")).toBeHidden();
    await expect(page.getByText("+49 30 7654321")).toBeHidden();
  });
});

test("a colleague's deal names its owner on a phone and a desktop without clipping the name", async ({
  page,
}) => {
  const [mine, other, hidden] = manyDeals(3);
  const owner = "Alexandra-Maria Oberhausen-Rheinland";
  await mockCallHome(page, {
    deals: [
      mine,
      {
        ...other,
        state: "waiting",
        reader_role: "account_owner",
        counts_for_today: false,
        action: undefined,
        colleague: { answering: { id: "owner", name: owner } },
      },
      {
        ...hidden,
        state: "review",
        reader_role: "account_owner",
        counts_for_today: false,
        action: undefined,
        colleague: { answering: { id: "", name: "" } },
      },
    ],
  });
  await page.goto("/");
  const sheet = page.locator(".sheet-columns");
  await page.getByRole("button", { name: /^Show .*waiting/ }).click();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(sheet.getByText(owner, { exact: false })).toBeVisible();
    await expect(sheet.getByText("A colleague’s deal")).toBeVisible();
    expect(await clipped(page, ".sheet-story-kicker")).toEqual([]);
    expect(
      await sheet.evaluate((el) => el.scrollWidth - el.clientWidth),
    ).toBeLessThanOrEqual(1);
  }
});

test("choosing a meeting shows the record and its outcomes in the same drawer", async ({
  page,
}) => {
  const id = "00000000-0000-4000-8000-000000000072";
  const title = "Renewal planning";
  const at = "2026-12-10T08:00:00Z";
  await mockCallHome(page, { deals: [] });
  await page.route(/\/v1\/home\/deals(\?.*)?$/, (route) =>
    route.fulfill({
      json: {
        ...homeWalkDeals,
        deals: [],
        leads: { rows: [] },
        other_work: [
          {
            id,
            title,
            source: "meeting_outcome",
            category: "meetings",
            level: 2,
            band: "keep_momentum",
            occurred_at: at,
            occurred_precision: "instant",
            actions: ["decide", "cancel"],
            version: 1,
            because: [{ kind: "outcome_unrecorded" }],
          },
        ],
        counts: {
          ...homeWalkDeals.counts,
          deals_need_you: 0,
          leads_need_you: 0,
          suggested: 0,
          other_things: 1,
          work_through: 1,
        },
      },
    }),
  );
  await page.route("**/v1/activities/" + id, (route) =>
    route.fulfill({
      json: {
        id,
        kind: "meeting",
        subject: title,
        body: "Check the renewal schedule.",
        occurred_at: at,
        occurred_precision: "instant",
        version: 1,
        links: [],
        writable: true,
        meeting_status: "booked",
        source: "manual",
        captured_by: "user",
        created_at: at,
        updated_at: at,
      },
    }),
  );
  await page.goto("/");
  await opener(page, 1).click();
  const panel = page.locator(".home-focus");
  await expect(
    panel.getByText("Check the renewal schedule.", { exact: false }),
  ).toBeVisible();
  await expect(
    panel.getByRole("button", { name: /^It happened/ }),
  ).toBeVisible();
  await expect(panel.getByRole("button", { name: "No-show" })).toBeVisible();
  await expect(panel.getByRole("button", { name: /^Open:/ })).toHaveCount(0);
  await expect(page.getByRole("dialog")).toHaveCount(1);
});
