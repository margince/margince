import { expect, type Locator, type Page, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import { mockApi } from "./seed";

// jsdom lays nothing out, so only a browser shows the page pane holding the
// reader's offset across a change of tab.

const ACCOUNT = "/#/companies/o-brandt";
const ABOVE = 66;

// A finger on the tab where it stands. Not locator.click(): its own scroll into
// view moves the pane before the press, which is the offset under test.
async function pressInPlace(page: Page, tab: Locator) {
  const box = await tab.boundingBox();
  if (!box) throw new Error("the tab has no box");
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  const onTop = await page.evaluate(
    ([px, py, name]) =>
      document.elementFromPoint(px, py)?.closest(`[data-tab="${name}"]`) !==
      null,
    [x, y, await tab.getAttribute("data-tab")] as const,
  );
  expect(onTop, "the tab is covered or off screen at the reader's offset").toBe(
    true,
  );
  await page.mouse.click(x, y);
}

// The strip's top against the pane's visible top, which runs under the bar.
function stripBelowVisibleTop(
  pane: Locator,
  sample: "current" | "before-press" | "at-press" = "current",
): Promise<number> {
  return pane.evaluate((element, sample) => {
    const read = () => {
      const row = element.querySelector(".recordtabs-row");
      if (!row) throw new Error("the record drew no tab strip");
      const underBar = Math.max(
        0,
        -Number.parseFloat(getComputedStyle(element).marginTop) || 0,
      );
      return (
        row.getBoundingClientRect().top -
        (element.getBoundingClientRect().top + underBar)
      );
    };
    if (sample === "before-press") {
      element.addEventListener(
        "click",
        () => element.setAttribute("data-strip-at-press", String(read())),
        { capture: true, once: true },
      );
    }
    if (sample === "at-press") {
      const atPress = element.getAttribute("data-strip-at-press");
      if (atPress === null) throw new Error("the tab was not pressed");
      return Number(atPress);
    }
    return read();
  }, sample);
}

// How far down the record its tab strip starts, whatever stands above the record.
function headRoom(page: Page): Promise<number> {
  return page.evaluate(() => {
    const record = document.querySelector(".record-split");
    const row = record?.querySelector(".recordtabs-row");
    if (!record || !row) throw new Error("the record drew no tab strip");
    return (
      row.getBoundingClientRect().top - record.getBoundingClientRect().top
    );
  });
}

// Puts the strip `below` px under the pane's visible top, once the body has
// stopped growing. A negative `below` leaves it above the screen.
async function placeStrip(pane: Locator, below: number): Promise<number> {
  let last = Number.NaN;
  await expect
    .poll(async () => {
      const height = await pane.evaluate((element) => element.scrollHeight);
      const settled = height === last;
      last = height;
      return settled;
    })
    .toBe(true);
  return pane.evaluate((element, gap) => {
    const row = element.querySelector<HTMLElement>(".recordtabs-row");
    if (!row) throw new Error("the record drew no tab strip");
    const underBar = Math.max(
      0,
      -Number.parseFloat(getComputedStyle(element).marginTop) || 0,
    );
    const strip =
      row.getBoundingClientRect().top -
      element.getBoundingClientRect().top +
      element.scrollTop;
    element.scrollTop = strip - underBar - gap;
    return Math.round(element.scrollTop);
  }, below);
}

// What the next tab draws, once the press has read the strip. It adds `above`
// px over the strip and a body long enough for any offset under test.
function onNextPress(page: Page, { above }: Readonly<{ above: number }>) {
  return page.evaluate((height) => {
    const block = (px: number) => {
      const element = document.createElement("div");
      element.style.blockSize = `${px}px`;
      element.style.flex = "none";
      return element;
    };
    document.addEventListener(
      "click",
      () => {
        const pane = document.querySelector(".main > .scroll");
        pane?.prepend(block(height));
        pane?.append(block(4000));
      },
      { once: true },
    );
  }, above);
}

// The distinct heights a hidden element is drawn at once `show` brings it back,
// over 60 frames, which outlast a fold's move.
async function heightsOnceShown(element: Locator, show: () => Promise<void>) {
  // In an object, since `evaluateHandle` would wait for a bare promise.
  const armed = await element.evaluateHandle((box) => ({
    drawn: new Promise<number[]>((resolve) => {
      const heights: number[] = [];
      let shownFor = 0;
      const frame = () => {
        if (box.getClientRects().length > 0) {
          shownFor += 1;
          heights.push(Math.round(box.getBoundingClientRect().height));
        }
        if (shownFor < 60) {
          requestAnimationFrame(frame);
        } else {
          resolve([...new Set(heights)]);
        }
      };
      requestAnimationFrame(frame);
    }),
  }));
  await show();
  return armed.evaluate(({ drawn }) => drawn);
}

test.describe("a tab switch on a phone", () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await mockApi(page);
    await page.goto(ACCOUNT);
    await expect(
      page.locator('.recordtabs-tab[data-tab="contacts"]'),
    ).toBeVisible();
    // The Overview's body has loaded: its skeleton holds a fixed height, so an
    // unchanged page height alone cannot tell a placeholder from the body.
    await expect(page.locator(".focus-card")).toBeVisible();
    await expect(page.locator(".main > .scroll .skeleton")).toHaveCount(0);
  });

  test("keeps the reader's place on the record", async ({ page }) => {
    const pane = page.locator(".main > .scroll");
    const contacts = page.locator('.recordtabs-tab[data-tab="contacts"]');
    const offset = await placeStrip(pane, 120);
    expect(offset, "the record is too short to scroll").toBeGreaterThan(0);

    // Capture the same geometry as the tab handler, after any layout motion.
    await stripBelowVisibleTop(pane, "before-press");
    const wholeHead = await headRoom(page);

    // The next tab draws a line above the strip, as a record's newest message
    // does off its overview.
    await onNextPress(page, { above: ABOVE });
    await pressInPlace(page, contacts);
    await expect(page).toHaveURL(/#\/companies\/o-brandt\/contacts$/);
    await expect(contacts).toHaveAttribute("aria-pressed", "true");

    // Past Overview a phone folds the record's head, which stands above the strip.
    const foldedAway = wholeHead - (await headRoom(page));
    expect(foldedAway, "the head did not fold").toBeGreaterThan(100);

    // Within a pixel: an offset is fractional on this display.
    await expect
      .poll(
        async () =>
          Math.abs(
            (await pane.evaluate((element) => element.scrollTop)) -
              (offset + ABOVE - foldedAway),
          ),
        { message: "the pane did not keep the strip where the reader left it" },
      )
      .toBeLessThanOrEqual(1);
    const below = await stripBelowVisibleTop(pane, "at-press");
    expect(await stripBelowVisibleTop(pane)).toBeCloseTo(below, 0);

    // Back on Overview the whole head returns above the strip, which stays put.
    const overview = page.locator('.recordtabs-tab[data-tab="overview"]');
    await pressInPlace(page, overview);
    await expect(overview).toHaveAttribute("aria-pressed", "true");
    await expect
      .poll(async () => Math.abs((await headRoom(page)) - wholeHead))
      .toBeLessThanOrEqual(1);
    await expect
      .poll(async () => Math.abs((await stripBelowVisibleTop(pane)) - below))
      .toBeLessThanOrEqual(1);
  });

  test("raises the pane just enough to show a strip left above the screen", async ({
    page,
  }) => {
    const pane = page.locator(".main > .scroll");
    const contacts = page.locator('.recordtabs-tab[data-tab="contacts"]');
    // A short overview cannot scroll its strip 300px off the screen, so the
    // pane gets a tail to scroll into.
    await pane.evaluate((element) => {
      const tail = document.createElement("div");
      tail.style.blockSize = "1000px";
      tail.style.flex = "none";
      element.append(tail);
    });
    const offset = await placeStrip(pane, -300);
    expect(await stripBelowVisibleTop(pane)).toBeLessThan(-250);
    const wholeHead = await headRoom(page);

    // A keyboard reader can press a tab the screen no longer shows.
    await onNextPress(page, { above: 0 });
    await contacts.evaluate((tab) => tab.focus({ preventScroll: true }));
    await page.keyboard.press("Enter");
    await expect(contacts).toHaveAttribute("aria-pressed", "true");

    await expect
      .poll(async () => Math.round(await stripBelowVisibleTop(pane)), {
        message: "the strip is not at the top of the visible pane",
      })
      .toBe(0);
    // The fold alone takes `foldedAway` off the offset; the pane goes further.
    const foldedAway = wholeHead - (await headRoom(page));
    expect(foldedAway, "the head did not fold").toBeGreaterThan(100);
    expect(
      await pane.evaluate((element) => element.scrollTop),
    ).toBeLessThan(offset - foldedAway - 250);
  });

  for (const panel of ["co.details.title", "co.assistant.title"] as const) {
    test(`shows an open ${panel} panel at its height from the first frame the head is back`, async ({
      page,
    }) => {
      const details = page.locator(".recorddetails-disclosure").filter({
        has: page.locator("summary", { hasText: de[panel] }),
      });
      const chevron = page.getByRole("button", {
        name: de["record.head.details"],
      });
      const shut = await details.evaluate((element) => element.clientHeight);
      await details.locator("summary").click();
      await expect(details).not.toHaveAttribute("data-folding");
      expect(
        await details.evaluate((element) => element.clientHeight),
      ).toBeGreaterThan(shut + 20);
      await page.locator('.recordtabs-tab[data-tab="contacts"]').click();
      await expect(details).toBeHidden();

      const unfolded = await heightsOnceShown(details, () => chevron.click());
      expect(unfolded).toEqual([unfolded.at(-1)]);

      // A late read can change the panel while it is hidden.
      await chevron.click();
      await expect(details).toBeHidden();
      await details.locator(".disclosure-body").evaluate((body) => {
        const late = document.createElement("div");
        late.style.blockSize = "90px";
        late.style.flex = "none";
        body.append(late);
      });
      const grown = await heightsOnceShown(details, () => chevron.click());
      expect(grown).toEqual([grown.at(-1)]);
      expect(grown[0]).toBeGreaterThan((unfolded[0] ?? 0) + 80);
    });
  }
});
