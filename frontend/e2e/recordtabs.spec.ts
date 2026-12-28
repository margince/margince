import { expect, type Locator, type Page, test } from "@playwright/test";
import { RECORDS } from "./records";
import { mockApi } from "./seed";
import { itemsOf } from "./waits";

/**
 * A record's tab strip stays inside the column it heads, whatever stands beside
 * it.
 *
 * Anything that makes the strip measure itself against a wider box than that
 * column draws it under whatever occupies the difference. On a record page that
 * is the card `RecordView` draws to the left of the tabs' sheet: the record's
 * head, with its details under it.
 *
 * A geometry test rather than a unit one, because the defect is layout: the
 * markup, the labels and the order were all correct while the page was wrong.
 * jsdom has no box model and would have passed throughout.
 *
 * The invariant belongs to the strip, so the sweep reads the one list of record
 * pages in `./records`. `src/app/recordcensus.test.ts` fails when a screen the
 * shell treats as a record page has no route in it.
 */

// Wide enough that the details card stands beside the sheet and can be run
// under. In a narrower row it stacks above, and the question does not arise.
const RAILED_WIDTHS = [1280, 1440, 1600];

async function openRecord(page: Page, route: string) {
  await mockApi(page);
  await page.goto(route);
  await expect(page.locator(".recordtabs-tab").first()).toBeVisible();
  // The details are what the strip must stand clear of: a page measured
  // without them would pass on every record.
  await expect(
    page.locator(".record-aside"),
    "the details pane is not open on arrival",
  ).toBeVisible();
}

async function boxOf(locator: Locator, name: string) {
  const box = await locator.boundingBox();
  if (!box) {
    throw new Error(`${name} has no box`);
  }
  return box;
}

test.describe("the record tab strip", () => {
  for (const record of RECORDS) {
    for (const width of RAILED_WIDTHS) {
      test(`is clear of the details pane on a ${record.name} at ${width}px`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 900 });
        await openRecord(page, record.route);

        const card = await boxOf(
          page.locator(".record-split-details"),
          "the details card",
        );
        const strip = await boxOf(page.locator(".recordtabs"), "the strip");
        expect(
          strip.y < card.y + card.height && strip.y + strip.height > card.y,
          "the details card does not stand beside the strip, so nothing here is measured",
        ).toBe(true);

        // The strip as well as its tabs: a breakout pads its tabs back into
        // place, so the strip alone runs under the card.
        const cardEnd = card.x + card.width;
        expect(
          strip.x,
          "the strip starts left of the details card's right edge, so it runs under the card",
        ).toBeGreaterThanOrEqual(cardEnd);
        for (const tab of await itemsOf(page.locator(".recordtabs-tab"))) {
          const name = `tab "${(await tab.textContent())?.trim()}"`;
          expect(
            (await boxOf(tab, name)).x,
            `${name} starts left of the details card's right edge, so it runs under the card`,
          ).toBeGreaterThanOrEqual(cardEnd);
        }
      });
    }
  }

  // The column is the sheet. `main.main` also holds the details card and the
  // page's gutters, so a strip can leave the sheet and still be inside it. The
  // strip's own tabs are no measure either: a breakout pads them back into place.
  //
  // Two widths, so a breakout whose error grows with the window shows at one.
  for (const record of RECORDS) {
    for (const width of [1440, 2200]) {
      test(`keeps the width of the column it sits in on a ${record.name} at ${width}px`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 900 });
        await openRecord(page, record.route);

        const strip = await boxOf(page.locator(".recordtabs"), "the strip");
        const column = await boxOf(
          page.locator(".record-split-sheet"),
          "the sheet",
        );
        // One pixel of tolerance: the boxes are laid out in fractional CSS pixels.
        expect(
          Math.abs(strip.x - column.x),
          "the strip does not start on its column's left edge",
        ).toBeLessThanOrEqual(1);
        expect(
          Math.abs(strip.x + strip.width - (column.x + column.width)),
          "the strip does not end on its column's right edge",
        ).toBeLessThanOrEqual(1);
      });
    }
  }

  // And the first tab's words open where the cards under it do.
  //
  // The tabs belong to the document on the sheet, so the first tab's words land
  // over the left edge of every card below it. Its box reaches one tab pad past
  // that edge, into the room the strip's margin gives, so the words are measured.
  for (const record of RECORDS) {
    test(`opens its first tab at the record column's own edge on a ${record.name}`, async ({
      page,
    }) => {
      await page.setViewportSize({ width: 2200, height: 900 });
      await openRecord(page, record.route);

      const firstWords = await page
        .locator(".recordtabs-tab")
        .first()
        .evaluate(
          (tab) =>
            tab.getBoundingClientRect().x +
            Number.parseFloat(getComputedStyle(tab).paddingLeft),
        );
      const column = page.locator(".record-split-feed");
      const columnStart = await column.evaluate((column) => {
        const box = column.getBoundingClientRect();
        const style = getComputedStyle(column);
        return (
          box.x +
          Number.parseFloat(style.borderLeftWidth) +
          Number.parseFloat(style.paddingLeft)
        );
      });
      // One pixel, the same tolerance the width assertions take: the boxes are
      // laid out in fractional CSS pixels.
      expect(
        Math.abs(firstWords - columnStart),
        "the first tab's words do not start where the record's column starts",
      ).toBeLessThanOrEqual(1);
    });
  }
});
