import { expect, type Page, test } from "@playwright/test";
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

test.describe("the record tab strip", () => {
  for (const record of RECORDS) {
    for (const width of RAILED_WIDTHS) {
      test(`is clear of the details pane on a ${record.name} at ${width}px`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 900 });
        await openRecord(page, record.route);

        const aside = await page.locator(".record-aside").boundingBox();
        const tabs = await itemsOf(page.locator(".recordtabs-tab"));
        expect(tabs.length).toBeGreaterThan(0);
        if (!aside) {
          throw new Error("the details pane is visible but has no box");
        }

        for (const tab of tabs) {
          const box = await tab.boundingBox();
          const label = (await tab.textContent())?.trim();
          if (!box) {
            throw new Error(`tab "${label}" has no box`);
          }
          // Only a box on the same row can cover a tab.
          const sameRow =
            box.y < aside.y + aside.height && box.y + box.height > aside.y;
          if (sameRow) {
            expect(
              box.x + box.width,
              `tab "${label}" ends right of the context column's left edge, so the column covers it`,
            ).toBeLessThanOrEqual(aside.x);
          }
        }
      });
    }
  }

  // The strip belongs to its column, on EVERY record that carries one.
  //
  // Measured against the column rather than against its own children, which is
  // what makes it fail when a breakout returns: a strip and its tabs move
  // TOGETHER under the broken rule, so any assertion comparing the two passes
  // in both states.
  //
  // Every record here can fail it: the breakout lives in `@container work`.
  // `mainClasses` opens that container for the screens RECORD_VIEW_SCREENS
  // names, the set `src/app/recordcensus.test.ts` holds `./records` against.
  // So every record swept here has a container to size itself from. A
  // record left out of the sweep is a record nobody notices is not being
  // measured.
  //
  // Two widths, so a breakout whose error grows with the window shows at one.
  for (const record of RECORDS) {
    for (const width of [1440, 2200]) {
      test(`keeps the width of the column it sits in on a ${record.name} at ${width}px`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height: 900 });
        await openRecord(page, record.route);

        const strip = await page.locator(".recordtabs").boundingBox();
        const column = await page.locator("main.main").boundingBox();
        if (!strip || !column) {
          throw new Error(
            "the strip and its column are visible but one has no box",
          );
        }
        // One pixel of tolerance: the boxes are laid out in fractional CSS pixels.
        expect(
          strip.x,
          "the strip starts left of its column",
        ).toBeGreaterThanOrEqual(column.x - 1);
        expect(
          strip.x + strip.width,
          "the strip runs past its column's right edge, which is where it reached under the context",
        ).toBeLessThanOrEqual(column.x + column.width + 1);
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
