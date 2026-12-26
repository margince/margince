// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Locator, type Page, test } from "@playwright/test";
import { expectShellRendered } from "./screens";
import { mockApi } from "./seed";

/**
 * When a line icon plays. The rule rests on `:hover`, `:focus-visible` and a
 * custom property that is empty or invalid, which only a real browser resolves.
 * It runs on the built stylesheet, where a minifier could drop the empty value.
 */

// A card that is one link with a button on it, a refused button, and a plain one.
async function plant(page: Page) {
  await page.evaluate(() => {
    const icon = document.querySelector(".line-icon:has([class^='icon-'])");
    if (!icon) throw new Error("the page draws no icon that moves");
    const box = document.createElement("div");
    box.dataset.testid = "box";
    box.style.cssText =
      "position:fixed;inset:0;z-index:9999;display:grid;gap:40px;padding:40px;background:canvas";
    box.innerHTML = `
      <button data-testid="plain">${icon.outerHTML}</button>
      <button data-testid="refused" aria-disabled="true">${icon.outerHTML}</button>
      <div role="button" tabindex="0" data-testid="card" data-icons-still style="padding:30px">
        ${icon.outerHTML}<button data-testid="inside">${icon.outerHTML}</button>
      </div>
      <div role="button" tabindex="0" data-testid="outer" style="padding:30px">
        <button data-testid="nested">${icon.outerHTML}</button>
      </div>
      <label data-testid="choice"><input type="radio" name="choice">${icon.outerHTML}</label>
      <fieldset disabled>
        <label data-testid="closed"><input type="radio" name="closed">${icon.outerHTML}</label>
      </fieldset>`;
    document.body.append(box);
  });
}

/** Whether the icon that is `control`'s own is set to play. */
const plays = (control: Locator) =>
  control.evaluate((element) => {
    const part = element.querySelector(".line-icon [class^='icon-']");
    return part !== null && getComputedStyle(part).animationName !== "none";
  });

async function open(page: Page) {
  await mockApi(page);
  await page.goto("/#/contacts");
  await expectShellRendered(page);
  // The motion's stylesheet loads once the page is idle.
  await page.waitForFunction(
    () =>
      getComputedStyle(document.documentElement).getPropertyValue(
        "--dur-icon",
      ) !== "" &&
      [...document.styleSheets].some((sheet) =>
        [...sheet.cssRules].some(
          (rule) =>
            rule instanceof CSSKeyframesRule && rule.name.startsWith("icon-"),
        ),
      ),
  );
  await plant(page);
}

test("an icon plays while its control is hovered, and stops after", async ({
  page,
}) => {
  await open(page);
  const plain = page.getByTestId("plain");
  expect(await plays(plain)).toBe(false);
  await plain.hover();
  expect(await plays(plain)).toBe(true);
  await page.mouse.move(0, 0);
  expect(await plays(plain)).toBe(false);
});

test("the keyboard's focus plays it too, and only the focused control's", async ({
  page,
}) => {
  await open(page);
  await page.getByTestId("plain").focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Shift+Tab");
  expect(await plays(page.getByTestId("plain"))).toBe(true);
  expect(await plays(page.getByTestId("inside"))).toBe(false);
});

test("a refused control and a card that is one link stay still", async ({
  page,
}) => {
  await open(page);
  await page.getByTestId("refused").hover();
  expect(await plays(page.getByTestId("refused"))).toBe(false);
  const card = page.getByTestId("card");
  await card.hover({ position: { x: 5, y: 5 } });
  expect(await plays(card)).toBe(false);
  expect(await plays(page.getByTestId("inside"))).toBe(false);
  await page.getByTestId("inside").hover();
  expect(await plays(page.getByTestId("inside"))).toBe(true);
  expect(await plays(card)).toBe(false);
});

test("a choice plays for its label's hover and its input's focus, unless refused", async ({
  page,
}) => {
  await open(page);
  const choice = page.getByTestId("choice");
  await choice.hover();
  expect(await plays(choice)).toBe(true);
  await page.mouse.move(0, 0);
  expect(await plays(choice)).toBe(false);
  await page.getByTestId("nested").focus();
  await page.keyboard.press("Tab");
  await expect(choice.getByRole("radio")).toBeFocused();
  expect(await plays(choice)).toBe(true);
  await page.getByTestId("closed").hover();
  expect(await plays(page.getByTestId("closed"))).toBe(false);
});

test("a list plays the option the arrows reach, not the one it opens on", async ({
  page,
}) => {
  await open(page);
  await page.getByTestId("box").evaluate((box) => box.remove());
  await page.mouse.move(0, 0);
  await page.keyboard.press("ControlOrMeta+k");
  const options = page.getByRole("option");
  await expect(options.first()).toHaveAttribute("aria-selected", "true");
  expect(await plays(options.first())).toBe(false);
  await page.keyboard.press("ArrowDown");
  await expect.poll(() => plays(options.nth(1))).toBe(true);
  expect(await plays(options.first())).toBe(false);
});

test("a control inside a hovered one waits for its own hover", async ({
  page,
}) => {
  await open(page);
  await page.getByTestId("outer").hover({ position: { x: 5, y: 5 } });
  expect(await plays(page.getByTestId("nested"))).toBe(false);
  await page.getByTestId("nested").hover();
  expect(await plays(page.getByTestId("nested"))).toBe(true);
});

test("reduced motion stops every icon", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await open(page);
  await page.getByTestId("plain").hover();
  expect(await plays(page.getByTestId("plain"))).toBe(false);
});

test.describe("on a touch screen", () => {
  test.use({ hasTouch: true, isMobile: true });

  test("a tap plays nothing", async ({ page }) => {
    await open(page);
    await page.getByTestId("plain").tap();
    expect(await plays(page.getByTestId("plain"))).toBe(false);
  });

  test("a list that opens plays nothing", async ({ page }) => {
    await open(page);
    await page.getByTestId("box").evaluate((box) => box.remove());
    await page.locator(".topbar-search").tap();
    const first = page.getByRole("option").first();
    await expect(first).toHaveAttribute("aria-selected", "true");
    expect(await plays(first)).toBe(false);
  });
});
