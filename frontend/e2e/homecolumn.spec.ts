import { expect, type Page, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { en } from "../src/i18n/en";
import { vi } from "../src/i18n/vi";
import { mockApi } from "./seed";

// The window scrolls the summary with the deals. The summary has no separate scrollbar.

const COLUMN = ".daily-front-side";

// The section's name in every catalog, so the check holds whichever locale the run pins.
const DONE_FOR_YOU = new RegExp(
  `^(${[en, de, vi]
    .map((catalog) =>
      catalog["brief.done.title"].replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
    )
    .join("|")})$`,
);

async function openHome(page: Page, height: number) {
  test.skip(
    Boolean(process.env.BASE_URL),
    "Home's cards come from the mock API's fixture.",
  );
  await page.setViewportSize({ width: 1280, height });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await mockApi(page);
  await page.goto("/#/home");
  // Done for you answers from a read of its own; the column is whole once it shows.
  await expect(
    page.locator(COLUMN).getByRole("region", { name: DONE_FOR_YOU }),
  ).toBeVisible();
}

// A card is cut when its own box is shorter than what it holds.
const cutCards = (page: Page) =>
  page
    .locator(COLUMN)
    .evaluate((column) =>
      [...column.children]
        .filter((card) => card.scrollHeight > card.clientHeight + 1)
        .map((card) => (card.textContent ?? "").trim().slice(0, 40)),
    );

test("a window shorter than Home scrolls the page to its last card and cuts no card", async ({
  page,
}) => {
  await openHome(page, 360);
  expect(await cutCards(page)).toEqual([]);
  const scroller = page.locator(".scroll");
  expect(
    await scroller.evaluate((el) => el.scrollHeight > el.clientHeight),
  ).toBe(true);

  // The wheel, not a script, so a scroller that only code can move fails.
  await page.locator(COLUMN).hover();
  await page.mouse.wheel(0, 5000);

  const lastCard = page.locator(`${COLUMN} > *`).last();
  await expect
    .poll(async () => {
      const card = await lastCard.boundingBox();
      const view = await scroller.boundingBox();
      return card !== null && view !== null
        ? card.y + card.height <= view.y + view.height
        : false;
    })
    .toBe(true);
});
