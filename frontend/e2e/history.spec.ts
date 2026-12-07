import { expect, type Locator, test } from "@playwright/test";
import { quarterSales } from "../src/features/analytics/analytics.overview.scenariodata";
import { de } from "../src/i18n/de";
import { brandt } from "./mockapi/fixtures";
import { page as companyPage } from "./mockapi/server";
import { mockApi } from "./seed";

/**
 * The address, and what Back does with it.
 *
 * A list's dials — its search, its order, its filters, its page size — used to
 * live in `useState`, so Back from a record arrived at an unfiltered list and a
 * link to "the list I am looking at" did not exist. These are the promises that
 * replaced that, driven the way a reader drives them: the browser's own Back
 * and Forward, never an in-app control that happens to go the same way.
 *
 * The mock serves one row per list whatever it is asked, so nothing here counts
 * rows. What is asserted instead is what the SERVER was asked for and what the
 * controls show — a narrowing the address claims but never sends would pass a
 * row count and still be broken.
 */

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

/** The `q` a request carries, or null for one that carries none. */
function searchOf(url: string): string | null {
  return new URL(url).searchParams.get("q");
}

const companies = (url: string) =>
  url.includes("/v1/companies") && !url.includes("/v1/companies/");

test("a filtered list is what Back returns to", async ({ page }) => {
  await page.goto("/#/companies");
  await page.getByRole("combobox", { name: "Suchen" }).fill("brandt");

  // The request is the proof the dial reached the server; the address is the
  // proof it can be returned to.
  await page.waitForRequest(
    (request) =>
      companies(request.url()) && searchOf(request.url()) === "brandt",
  );
  await expect(page).toHaveURL(/[?&]q=brandt/);

  // Scoped to the page body: the rail now heads with the installation's own
  // company, and this fixture's company is also called Brandt, so an unscoped
  // /Brandt/ link would be the rail's home link rather than the row.
  await page
    .getByRole("main")
    .getByRole("link", { name: /Brandt/ })
    .first()
    .click();
  await expect(page).toHaveURL(/#\/companies\/o-brandt/);

  await page.goBack();

  // Both halves, because either alone is a broken screen: an address carrying
  // a filter over a list that never asked for one, or a filtered list at an
  // address nobody can share.
  await expect(page).toHaveURL(/[?&]q=brandt/);
  await expect(page.getByRole("combobox", { name: "Suchen" })).toHaveValue(
    "brandt",
  );
});

test("a link opens the list it was copied from", async ({ page }) => {
  // Nobody typed here: this is somebody else's address, pasted cold.
  const asked = page.waitForRequest(
    (request) =>
      companies(request.url()) && searchOf(request.url()) === "brandt",
  );
  await page.goto("/#/companies?q=brandt&sort=name");

  expect(new URL((await asked).url()).searchParams.get("sort")).toBe("name");
  await expect(page.getByRole("combobox", { name: "Suchen" })).toHaveValue(
    "brandt",
  );
});

test("turning several dials does not bury the way out", async ({ page }) => {
  // Each dial REPLACES the entry rather than pushing one. Back is the one key
  // that exists for getting out of things, and a reader who narrowed a list
  // four ways must not have to press it five times to leave.
  await page.goto("/#/home");
  await page.goto("/#/companies");

  await page.getByRole("combobox", { name: "Suchen" }).fill("brandt");
  await page.waitForRequest(
    (request) =>
      companies(request.url()) && searchOf(request.url()) === "brandt",
  );
  await page.getByRole("combobox", { name: "Suchen" }).fill("brandt gmbh");
  await page.waitForRequest(
    (request) =>
      companies(request.url()) && searchOf(request.url()) === "brandt gmbh",
  );

  await page.goBack();
  await expect(page).toHaveURL(/#\/home$/);
});

test("Forward returns to the list Back left", async ({ page }) => {
  await page.goto("/#/companies");
  await page.getByRole("combobox", { name: "Suchen" }).fill("brandt");
  await page.waitForRequest(
    (request) =>
      companies(request.url()) && searchOf(request.url()) === "brandt",
  );
  await expect(page).toHaveURL(/[?&]q=brandt/);

  await page
    .getByRole("main")
    .getByRole("link", { name: /Brandt/ })
    .first()
    .click();
  await expect(page).toHaveURL(/#\/companies\/o-brandt/);

  await page.goBack();
  await expect(page).toHaveURL(/[?&]q=brandt/);

  await page.goForward();
  await expect(page).toHaveURL(/#\/companies\/o-brandt/);
});

test("the address survives a reload, so a filtered list can be refreshed", async ({
  page,
}) => {
  await page.goto("/#/companies?q=brandt");
  await expect(page.getByRole("combobox", { name: "Suchen" })).toHaveValue(
    "brandt",
  );

  await page.reload();

  await expect(page).toHaveURL(/[?&]q=brandt/);
  await expect(page.getByRole("combobox", { name: "Suchen" })).toHaveValue(
    "brandt",
  );
});

test("an account's tab is an address, and Back steps between tabs", async ({
  page,
}) => {
  // The contact page has had this; the account page — the record a rep opens
  // most — kept its tab in `useState`, so a tab could not be linked to and
  // Back from one left the account altogether.
  await page.goto("/#/companies/o-brandt");
  await page.getByRole("button", { name: "Aufgaben", exact: true }).click();
  await expect(page).toHaveURL(/#\/companies\/o-brandt\/tasks$/);

  await page.getByRole("button", { name: "Verlauf", exact: true }).click();
  await expect(page).toHaveURL(/#\/companies\/o-brandt\/timeline$/);

  await page.goBack();
  await expect(page).toHaveURL(/#\/companies\/o-brandt\/tasks$/);
});

// A record id a card path can name: the seed's ids are not UUIDs, and the
// card path takes nothing else.
const mirroredCompanyId = "0195c3a0-0000-7000-8000-00000000c0de";

test("a pasted record link opens at the root, and Back and Forward walk it", async ({
  page,
}) => {
  // The link arrives at the record's card path, which a preview fetcher reads.
  // The bar then names the record once, in its fragment, and every entry of
  // the walk stays on the `/` path.
  await page.route(`**/v1/companies/${mirroredCompanyId}`, (route) =>
    route.fulfill({ json: { ...brandt, id: mirroredCompanyId } }),
  );
  const health = page
    .getByRole("main")
    .getByRole("heading", { name: de["settings.tab.system-health"] })
    .first();
  const record = page
    .getByRole("main")
    .getByRole("heading", { name: brandt.display_name, level: 1 });
  const onRecord = new RegExp(
    `^https?://[^/]+/#/companies/${mirroredCompanyId}$`,
  );

  await page.goto("/#/settings/system-health");
  await expect(health).toBeVisible();
  await page.goto(
    `/r/companies/${mirroredCompanyId}#/companies/${mirroredCompanyId}`,
  );
  await expect(page).toHaveURL(onRecord);
  await expect(record).toBeVisible();
  await page.getByRole("button", { name: "Verlauf", exact: true }).click();
  await expect(page).toHaveURL(/\/timeline$/);

  await page.goBack();
  await expect(page).toHaveURL(new RegExp(`${mirroredCompanyId}$`));
  await expect(record).toBeVisible();

  await page.goBack();
  await expect(page).toHaveURL(/\/#\/settings\/system-health$/);
  await expect(health).toBeVisible();
  await expect(record).toBeHidden();

  await page.goForward();
  await expect(page).toHaveURL(onRecord);
  await expect(record).toBeVisible();
  await expect(health).toBeHidden();
});

test("a linked tab opens on that tab, not on the overview", async ({
  page,
}) => {
  await page.goto("/#/companies/o-brandt/tasks");
  await expect(page.getByRole("button", { name: "Aufgaben" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
});

test("a section is an address, and Back steps between sections", async ({
  page,
}) => {
  await page.goto("/#/analytics");
  // The overview hands its question to the next section once it has one,
  // and its filter bar is drawn with that question. A tab pressed before
  // then opens the section on its own defaults, with nothing in the address.
  await expect(
    page.getByRole("group", { name: de["analytics.filters"] }),
  ).toBeVisible();
  await page
    .getByRole("group", { name: "Analytics-Bereiche" })
    .getByRole("button", { name: "Pipeline", exact: true })
    .click();
  await expect(page).toHaveURL(/#\/analytics\/pipeline\?/);
  const question = new URLSearchParams(page.url().split("?")[1]);
  expect(question.get("period")).toBe("this_quarter");
  expect(question.get("scope")).toBe("workspace");
  expect(question.get("pipeline")).toBe("pl");

  await page.goBack();
  await expect(page).toHaveURL(/#\/analytics$/);
});

// The nearest box that scrolls the element, which is the content column: the
// document itself is one viewport tall and never moves.
function scrolledBy(element: Locator): Promise<number> {
  return element.evaluate((node) => {
    let box = node.parentElement;
    while (box && box.scrollHeight <= box.clientHeight) box = box.parentElement;
    return box?.scrollTop ?? 0;
  });
}

test("Back from Forecast returns to Sales review's question, place and focused card", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 360 });
  await page.route(/\/v1\/analytics\/evaluate/, (route) =>
    route.fulfill({
      json: quarterSales(),
    }),
  );
  await page.goto("/#/analytics/overview?overview=sales", {
    waitUntil: "networkidle",
  });
  // On a quarter the second reading, the forecast, is a tab over the chart.
  // Its door to the Forecast section is at the chart's foot.
  await page
    .getByRole("region", { name: de["analytics.overview.readings"] })
    .locator("section.stat-card")
    .nth(1)
    .getByRole("button", { name: de["stat.chart"], exact: true })
    .click();
  const door = page.getByRole("link", {
    name: de["analytics.hero.openForecast"],
    exact: true,
  });
  await door.scrollIntoViewIfNeeded();
  const before = await scrolledBy(door);
  const overview = page.url();

  await door.click();
  await expect(page).toHaveURL(/#\/analytics\/forecast\?/);
  await page.goBack();

  await expect(page).toHaveURL(overview);
  await expect(door).toBeFocused();
  expect(Math.abs((await scrolledBy(door)) - before)).toBeLessThanOrEqual(50);

  await page.goForward();
  await expect(page).toHaveURL(/#\/analytics\/forecast\?.*pipeline=/);
});

test("the deals board remembers its pipeline and its view in the address", async ({
  page,
}) => {
  // The deals screen hand-rolls its own list query because it drives a board as
  // well as a table, and none of it was addressable: the pipeline, the
  // board/table choice and every filter were lost on a reload.
  await page.goto("/#/deals?view=table&pipeline_id=pl-1");
  await expect(page).toHaveURL(/view=table/);
  await expect(page).toHaveURL(/pipeline_id=pl-1/);

  await page.reload();

  await expect(page).toHaveURL(/view=table/);
  await expect(page).toHaveURL(/pipeline_id=pl-1/);
});

test("paging is in the address, and Back returns to the page you left", async ({
  page,
}) => {
  // Page one is spelled by ABSENCE, so an address only carries a page once the
  // reader has moved off the first — a dial in front of somebody who turned
  // nothing is noise.
  // A second page needs more than one page of companies. An address naming a
  // page the list does not reach is brought back to its last page.
  await page.route(/\/companies(\?|$)/, (route) =>
    route.fulfill({
      json: companyPage([
        ...Array.from({ length: 25 }, (_, at) => ({
          ...brandt,
          id: `o-filler-${at}`,
          name: `Filler ${at}`,
        })),
        brandt,
      ]),
    }),
  );
  await page.goto("/#/companies");
  await expect(page).not.toHaveURL(/[?&]page=/);

  await page.goto("/#/companies?page=2");
  await page
    .getByRole("main")
    .getByRole("link", { name: /Brandt/ })
    .first()
    .click();
  await expect(page).toHaveURL(/#\/companies\/o-brandt/);

  await page.goBack();
  await expect(page).toHaveURL(/[?&]page=2/);
});

test("a saved view moves the board to the pipeline it was saved on", async ({
  page,
}) => {
  // The pipeline is a DRAWING dial: held in the address, held out of the
  // request, and therefore carried across a list write rather than serialized
  // by the list codec. Carrying it unconditionally overwrote the pipeline a
  // saved view had just asked for, so the tab lit up while the board kept
  // showing the previous pipeline's stages.
  // The address already names a board — the state a reader is in the moment
  // they press a view's tab, and the value that used to win over the view.
  await page.goto("/#/deals?pipeline_id=pl");
  await expect(page.getByRole("region", { name: "Qualify" })).toBeVisible();

  await page.getByRole("button", { name: "Partner deals" }).click();

  // The address AND the board, because either alone is the defect: an address
  // naming the view's pipeline over stage columns from the other one is exactly
  // what a reader saw.
  await expect(page).toHaveURL(/pipeline_id=pl-partner/);
  await expect(page.getByRole("region", { name: "Referred" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Qualify" })).toHaveCount(0);
});

test("the leads board is an address", async ({ page }) => {
  await page.goto("/#/leads?view=board");
  await expect(page).toHaveURL(/view=board/);
  await page.reload();
  await expect(page).toHaveURL(/view=board/);
});
