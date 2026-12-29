// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { en } from "../src/i18n/en";
import { meFixture } from "../src/testing/mefixture";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { expectShellRendered } from "./screens";
import { mockApi, servePrincipal } from "./seed";
import { completeCopyLoaded, pageOverflow } from "./waits";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

/**
 * The one account affordance, at the foot of the sidebar.
 *
 * Scoped to the top bar's trailing cluster, because its place is part of the
 * contract: the end of the session strip, opposite the trail.
 * A bare name lookup would also pass for a second account control elsewhere.
 * The name is a substring because the accessible name also carries who is
 * signed in (WCAG 2.5.3).
 */
function accountTrigger(page: Page) {
  return page.locator(".topbar .topbar-trail").getByRole("button", {
    name: "Konto",
  });
}

// The translated destinations are an acceptance expectation, independent of
// NAV_GROUPS: importing production's list would only prove it renders itself.
// The Worklist row opens the work queue as a drawer over Home.
const primaryDestinations = [
  "Home",
  "Kontakte",
  "Unternehmen",
  "Leads",
  "Deals",
  "Worklist",
  "Projekte",
  "Filter und Ansichten",
  "Analytics",
  "Mein Fortschritt",
  "Umsatzziele",
];

// settleAnimations' own case. No other test here touches a WAAPI-driven control
// before sweeping, so they pass whether or not an in-flight animation settles.
//
// The design system's Select animates its ~140ms open through the Web Animations
// API. It reads prefers-reduced-motion at render time, so emulating after a
// click cannot stop that animation.
// The case runs on a bare element so it tests the harness, not whichever
// screen carries a Select today.
test("the settle waits for an animation already in flight to land", async ({
  page,
}) => {
  await page.goto("/#/home");
  // Anchored before the animation starts, because boot has finite animations of
  // its own (the Core's fallback dress fades out over 300ms).
  // A settle during boot would report those instead of the case's animation.
  await expect(page.locator("nav.rail .navlevel a.navitem")).toHaveCount(
    primaryDestinations.length,
  );
  await settleAnimations(page);

  await page.evaluate(() => {
    // What Select does: a finite WAAPI animation on a real element, started
    // before reduced motion is emulated. `animation: none` does not govern it.
    document.body.animate([{ opacity: 1 }, { opacity: 0.5 }], {
      duration: 140,
      iterations: 1,
    });
  });

  // Without the landing wait this fails mid-flight, and axe would read a frame
  // of the animation.
  await settleAnimations(page);
});

test("AC-shell-1: the rail renders the primary destinations in order", {
  tag: "@smoke",
}, async ({ page }) => {
  await page.goto("/#/home");
  // evaluateAll never waits. Anchor on the rendered count first, or the read
  // races the auth splash and sees an empty rail.
  // Scoped to the shown level: its rows are the destinations.
  // The foot's Settings door shares the `.navitem` class but is not one of them.
  await expect(page.locator("nav.rail .navlevel a.navitem")).toHaveCount(
    primaryDestinations.length,
  );
  const labels = await page
    .locator("nav.rail .navlevel a.navitem")
    .evaluateAll((links) =>
      links.map((link) => link.getAttribute("aria-label")),
    );
  expect(labels).toEqual(primaryDestinations);
});

test("AC-shell-2: exactly one rail item is active and tracks the route", async ({
  page,
}) => {
  await page.goto("/#/deals");
  await expect(page.locator("nav.rail a.navitem.active")).toHaveCount(1);
  await expect(page.locator("nav.rail a.navitem.active")).toHaveAttribute(
    "aria-label",
    "Deals",
  );
  await page.locator('nav.rail a[aria-label="Analytics"]').click();
  await expect(page.locator("nav.rail a.navitem.active")).toHaveAttribute(
    "aria-label",
    "Analytics",
  );
  await expect(page.locator("nav.rail a.navitem.active")).toHaveCount(1);
});

// One page-level heading per railed page, and it names the page. On a list, a
// report or a settings surface the shell's page head mints it. On a RECORD the
// record's own identity block is it, so the name is never at heading level twice.
test("AC-shell-1k: one h1 per railed page, and on a record it is the record's own", async ({
  page,
}) => {
  await page.goto("/#/contacts");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Kontakte");

  await page.goto("/#/contacts/p-anna");
  const heading = page.getByRole("heading", { level: 1 });
  await expect(heading).toHaveCount(1);
  await expect(heading).toHaveText("Anna Weber");
  await expect(page.locator(".record-split-head h1")).toHaveText("Anna Weber");
  // The way back to the list is the top bar's Back control.
  await expect(
    page.locator(".topbar").getByRole("button", { name: de["shell.back"] }),
  ).toBeVisible();

  // An id segment that names no record is named in words, never as its slug.
  // The h1 names the privacy surface; "Settings" belongs to the rail heading.
  // "privacy" is a route slug no reader should see.
  await page.goto("/#/settings/privacy");
  const settingsHeading = page.getByRole("heading", { level: 1 });
  await expect(settingsHeading).toHaveCount(1);
  await expect(settingsHeading).toHaveText("Datenschutz und Aufbewahrung");
  await expect(page.locator(".rail .navheading").first()).toHaveText(
    "Einstellungen",
  );
  await expect(page.locator("main")).not.toContainText("privacy");
});

// While the next page's code loads, the chrome names the page on screen. After
// 200 ms the frame is busy and names the page on its way.
test("AC-shell-1l: a page still loading keeps the old page's name and says it is loading", async ({
  page,
}) => {
  // Held from the start, so the idle warm-up cannot fetch it ahead of the move.
  const settingsCode = (url: URL) =>
    /\/assets\/App\.settings-[^/]+\.js$/.test(url.pathname);
  const held: (() => Promise<void>)[] = [];
  await page.route(settingsCode, (route) => {
    held.push(() => route.continue());
  });
  await page.goto("/#/analytics");
  const heading = page.getByRole("heading", { level: 1 });
  await expect(heading).toHaveText(de["nav.analytics"]);
  // The shell names the bar's page before any body lands, so wait for the body.
  await expect(
    page.locator("main .pending").filter({ hasText: de["common.loading"] }),
  ).toHaveCount(0);
  await settleAnimations(page);

  await page.evaluate(() => {
    window.location.hash = "#/settings/privacy";
  });
  await expect.poll(() => held.length).toBeGreaterThan(0);
  await expect(page.locator("main > .scroll")).toHaveAttribute(
    "aria-busy",
    "true",
  );
  await expect(page.locator(".pagewait")).toHaveText(
    de["shell.pageLoading"].replace("{page}", de["settings.tab.privacy"]),
  );
  const statusInBusy = await page
    .locator(".pagewait")
    .evaluate((region) => region.closest("[aria-busy]") !== null);
  expect(statusInBusy).toBe(false);
  await expect(heading).toHaveCount(1);
  await expect(heading).toHaveText(de["nav.analytics"]);
  expect(await page.title()).toMatch(new RegExp(`^${de["nav.analytics"]} · `));
  await expectNoAaViolations(page, "analytics, leaving for settings/privacy");

  await page.unroute(settingsCode);
  for (const release of held) await release();
  await expect(heading).toHaveText(de["settings.tab.privacy"]);
  await expect(page.locator("main > .scroll")).not.toHaveAttribute("aria-busy");
});

test("AC-shell-3/4/5: ⌘K opens focused+empty, filters, Enter navigates", async ({
  page,
}) => {
  await openForKeys(page, "home");
  await page.keyboard.press("ControlOrMeta+k");
  const input = page.getByRole("combobox", { name: "Befehlspalette" });
  await expect(input).toBeFocused();
  // "Pipeline" is the row's old label, kept as an alias.
  // Typing it must still land on the screen for readers who know the old name.
  await input.fill("Pipeline");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#\/deals$/);
});

// A dialog makes the rest of the app unreachable, the palette with it. Raised
// over one, Escape closed the dialog underneath and left the palette standing.
test("AC-shell-3: ⌘K does nothing while a dialog is up", async ({ page }) => {
  await page.goto("/#/deals/new");
  const form = page.getByRole("dialog", { name: "Neuer Deal" });
  await expect(form).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  await page.keyboard.press("Escape");
  await expect(form).toHaveCount(0);
  await expect(
    page.getByRole("combobox", { name: "Befehlspalette" }),
  ).toHaveCount(0);
});

test("AC-shell-7: the top bar's search opens the palette, and Enter on a row closes it for good", async ({
  page,
}) => {
  await page.goto("/#/home");
  await completeCopyLoaded(page);
  const input = page.getByRole("combobox", { name: "Befehlspalette" });
  const topbar = page.locator(".topbar");
  // One search affordance in the product, and it is the centre of the session
  // strip. It is a button, never a field: the palette owns the query, and this
  // criterion forbids a second input taking one here.
  await expect(topbar.locator("input")).toHaveCount(0);
  await topbar.locator(".topbar-search").click();
  await expect(input).toBeVisible();
  // Search is not a destination, so the links AC-shell-1 counts stay unchanged.
  await expect(page.locator("nav.rail .navlevel a.navitem")).toHaveCount(
    primaryDestinations.length,
  );
  await input.fill("Pipeline");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#\/deals$/);
  await expect(input).toHaveCount(0);
});

// Help and feedback is a submenu of real menu items, and the shortcuts it opens
// are a dialog. Both are swept by axe in the state a reader reaches them in.
test("help and feedback and the keyboard shortcuts meet AA", async ({
  page,
}) => {
  await page.goto("/#/home");
  await page.waitForLoadState("networkidle");
  await accountTrigger(page).click();
  const help = page
    .locator(".topbar [role='menu']")
    .first()
    .getByRole("menuitem", { name: de["shell.helpMenu"] });
  await help.press("ArrowRight");
  const submenu = page.getByRole("menu", { name: de["shell.helpMenu"] });
  await expect(submenu.getByRole("menuitem").first()).toBeFocused();
  await settleAnimations(page);
  await expectNoAaViolations(page, "home — help and feedback");

  await submenu
    .getByRole("menuitem", { name: de["shell.help.shortcuts"] })
    .click();
  const dialog = page.getByRole("dialog", { name: de["shell.help.shortcuts"] });
  await expect(dialog).toBeVisible();
  await settleAnimations(page);
  await expectNoAaViolations(page, "home — keyboard shortcuts");
  await page.keyboard.press("Escape");
  await expect(accountTrigger(page)).toBeFocused();
});

test("About Margince meets AA", async ({ page }) => {
  await page.goto("/#/home");
  await page.waitForLoadState("networkidle");
  await accountTrigger(page).click();
  await page
    .locator(".topbar [role='menu']")
    .first()
    .getByRole("menuitem", { name: de["shell.helpMenu"] })
    .press("ArrowRight");
  await page
    .getByRole("menu", { name: de["shell.helpMenu"] })
    .getByRole("menuitem", { name: de["about.title"] })
    .click();
  const dialog = page.getByRole("dialog", { name: de["about.title"] });
  await expect(dialog).toBeVisible();
  await settleAnimations(page);
  await expectNoAaViolations(page, "home — about margince");
  await page.keyboard.press("Escape");
  await expect(accountTrigger(page)).toBeFocused();
});

// The sidebar's toggle at the rail's foot, swept in both states.
// Collapsed, its tip is open while axe reads the page.
test("the sidebar toggle at the rail's foot meets AA in both states", async ({
  page,
}) => {
  await page.goto("/#/home");
  await page.waitForLoadState("networkidle");
  const rail = page.locator("nav.rail");
  const collapse = rail.getByRole("button", { name: de["shell.collapse"] });
  await expect(collapse).toHaveAttribute("aria-expanded", "true");
  await settleAnimations(page);
  await expectNoAaViolations(page, "home: rail expanded, its toggle row");

  await collapse.click();
  const expand = rail.getByRole("button", { name: de["shell.expand"] });
  await expect(expand).toHaveAttribute("aria-expanded", "false");
  await expect(rail.getByRole("tooltip")).toHaveCount(0);
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab");
  await expect(expand).toBeFocused();
  await expect(rail.getByRole("tooltip")).toBeVisible();
  await settleAnimations(page);
  await expectNoAaViolations(page, "home: rail collapsed, its toggle's tip");
});

// Headless Chromium never offers to install, so the test makes the offer itself.
for (const colorScheme of ["light", "dark"] as const) {
  test.describe(`the install hint on Home at 390px in ${colorScheme}`, () => {
    test.use({
      viewport: { width: 390, height: 844 },
      hasTouch: true,
      isMobile: true,
      colorScheme,
    });

    test("meets AA, sits in the tab order, and Not now hands focus to the page", async ({
      page,
    }) => {
      await page.addInitScript(() => {
        const earlier = new Date(Date.now() - 2 * 86_400_000);
        window.localStorage.setItem(
          "margince.installHint",
          JSON.stringify({ firstDay: earlier.toISOString().slice(0, 10) }),
        );
      });
      await page.goto("/#/home");
      await expectShellRendered(page);
      await page.evaluate(() => {
        const offer = Object.assign(
          new Event("beforeinstallprompt", { cancelable: true }),
          {
            platforms: ["web"],
            userChoice: Promise.resolve({
              outcome: "dismissed",
              platform: "web",
            }),
            prompt: async () => undefined,
          },
        );
        window.dispatchEvent(offer);
      });
      const hint = page.locator(".appbanner", {
        hasText: de["installHint.title"],
      });
      await expect(hint).toBeVisible();
      await settleAnimations(page);
      await expectNoAaViolations(
        page,
        `home — install hint (390px, ${colorScheme})`,
      );
      expect(await pageOverflow(page)).toEqual([]);

      const install = hint.getByRole("button", {
        name: de["settings.installAppAction"],
      });
      const notNow = hint.getByRole("button", {
        name: de["installHint.notNow"],
      });
      await notNow.focus();
      await page.keyboard.press("Tab");
      await expect(install).toBeFocused();
      await page.keyboard.press("Shift+Tab");
      await expect(notNow).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(hint).toHaveCount(0);
      expect(
        await page.evaluate(
          () =>
            document.activeElement !== null &&
            document.activeElement !== document.body,
        ),
      ).toBe(true);
    });
  });
}

// A page whose heading has drawn, with focus out of every field, so a key
// press reaches the app's shortcuts. Home's heading paints before the copy the
// palette draws from, so ⌘K and `/` would otherwise wait on that download too.
async function openForKeys(page: Page, hash: string) {
  await page.goto(`/#/${hash}`);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await completeCopyLoaded(page);
  await page.evaluate(() => {
    const focused = document.activeElement;
    if (focused instanceof HTMLElement) {
      focused.blur();
    }
  });
}

test("keyboard shortcuts: / opens search", async ({ page }) => {
  await openForKeys(page, "home");
  await page.keyboard.press("/");
  await expect(
    page.getByRole("combobox", { name: "Befehlspalette" }),
  ).toBeFocused();
});

test("keyboard shortcuts: G then C goes to Contacts, G then D to Deals", async ({
  page,
}) => {
  await openForKeys(page, "home");
  await page.keyboard.press("g");
  await page.keyboard.press("c");
  // The list may already have spelled its opening sort into the address.
  await expect(page).toHaveURL(/#\/contacts(\?[^/]*)?$/);

  await openForKeys(page, "home");
  await page.keyboard.press("g");
  await page.keyboard.press("d");
  await expect(page).toHaveURL(/#\/deals$/);
});

test("keyboard shortcuts: keys typed into a field stay in the field", async ({
  page,
}) => {
  await openForKeys(page, "settings/audit");
  const field = page.getByRole("textbox", {
    name: de["settings.auditEntityId"],
  });
  await field.click();
  await field.pressSequentially("gc?");
  await expect(field).toHaveValue("gc?");
  await expect(page).toHaveURL(/#\/settings\/audit/);
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("keyboard shortcuts: with single keys off, ? does nothing and ⌘K still opens search", async ({
  page,
}) => {
  await openForKeys(page, "settings/account");
  const singleKeys = page.getByRole("switch", {
    name: de["account.singleKeyShortcuts"],
  });
  await expect(singleKeys).toBeChecked();
  await singleKeys.click();
  await expect(singleKeys).not.toBeChecked();

  await openForKeys(page, "home");
  await page.keyboard.press("?");
  // ⌘K lands after ?, so the palette on screen proves ? was already heard.
  await page.keyboard.press("ControlOrMeta+k");
  await expect(
    page.getByRole("combobox", { name: "Befehlspalette" }),
  ).toBeFocused();
  await expect(
    page.getByRole("dialog", { name: de["shell.help.shortcuts"] }),
  ).toHaveCount(0);
});

test("keyboard shortcuts: N on a contact opens Log activity", async ({
  page,
}) => {
  await openForKeys(page, "contacts/p-anna");
  await expect(page.locator('button[aria-keyshortcuts="n"]')).toBeEnabled();
  await page.keyboard.press("n");
  await expect(
    page.getByRole("dialog", { name: de["log.title"] }),
  ).toBeVisible();
});

test("the locale switch flips the chrome DE↔EN", async ({ page }) => {
  await page.goto("/#/home");
  await expect(page.locator('nav.rail a[aria-label="Kontakte"]')).toBeVisible();
  // The language is a preference, not a destination, so it lives on
  // Settings → Account.
  // Three locales ship, so the control is a list: a toggle cannot say where the
  // next click lands.
  await page.goto("/#/settings/account");
  // A card title on the page, so the check below reads chrome the language
  // control does not draw itself.
  await expect(
    page.getByRole("heading", { name: de["account.signInCard"] }),
  ).toBeVisible();
  await page.getByRole("combobox", { name: "Sprache" }).click();
  await page.getByRole("option", { name: "English" }).click();
  // The pick waits in the page's save bar; the language turns once it is saved.
  await page
    .getByRole("region", { name: de["saveBar.unsaved"] })
    .getByRole("button", { name: de["saveBar.save"], exact: true })
    .click();
  // The whole page follows the choice, not only the control, because every word
  // on it comes from the catalog that just changed.
  await expect(
    page.getByRole("heading", { name: en["account.signInCard"] }),
  ).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Language" })).toBeVisible();
});

/**
 * Where the language control's focus contract is actually testable.
 *
 * The jsdom suite (`src/design-system/select.test.tsx`) asserts the same
 * restoration, but jsdom keeps `document.activeElement` on a detached node.
 * There, a list that closed without handing focus back still reads as focused.
 * Only a browser drops focus to `<body>`, and these two tests catch that.
 * This is the only in-app language control, so its reader is least able to
 * recover from losing focus.
 */
test("Escape closes the language list back onto its control", async ({
  page,
}) => {
  await page.goto("/#/settings/account");
  const trigger = page.getByRole("combobox", { name: "Sprache" });
  await trigger.click();
  const list = page.getByRole("listbox");
  await expect(list).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(list).toHaveCount(0);
  await expect(trigger).toBeFocused();
});

test("Tab closes the language list and carries on", async ({ page }) => {
  await page.goto("/#/settings/account");
  const trigger = page.getByRole("combobox", { name: "Sprache" });
  await trigger.click();
  const list = page.getByRole("listbox");
  await expect(list).toBeVisible();
  await page.keyboard.press("Tab");
  await expect(list).toHaveCount(0);
  // Tab means the reader is leaving, so focus lands on the next control.
  // It must land neither on the trigger nor nowhere.
  await expect(trigger).not.toBeFocused();
  await expect(page.locator("body")).not.toBeFocused();
});

test("the question before a picture is removed on Settings → Account meets AA", async ({
  page,
}) => {
  test.skip(!!process.env.BASE_URL, "The stored picture is a mock fixture.");
  const me = meFixture({ roles: ["rep"] });
  me.user.avatar_url = "/v1/users/me/avatar?v=1";
  me.user.locale = "de";
  await servePrincipal(page, me);
  await page.goto("/#/settings/account");
  await page.getByRole("button", { name: de["account.pictureEdit"] }).click();
  await page.getByRole("button", { name: de["account.pictureRemove"] }).click();
  const dialog = page.getByRole("dialog", {
    name: de["account.pictureRemoveTitle"],
  });
  await expect(dialog).toBeVisible();
  await expectNoAaViolations(page, "settings/account: remove picture asked");
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: de["account.pictureEdit"] }),
  ).toBeFocused();
});

test.describe("the Email signature dialog under a thumb", () => {
  test.use({
    viewport: { width: 390, height: 844 },
    hasTouch: true,
    isMobile: true,
  });

  test("its close button stands clear of the text below the title", async ({
    page,
  }) => {
    test.skip(!!process.env.BASE_URL, "The empty signature is a mock fixture.");
    await page.goto("/#/settings/account");
    await page
      .getByRole("button", { name: de["settings.signatureEdit"] })
      .tap();
    const dialog = page.getByRole("dialog", { name: de["settings.signature"] });
    await expect(dialog).toBeVisible();
    await settleAnimations(page);
    const close = await dialog
      .getByRole("button", { name: de["common.close"], exact: true })
      .boundingBox();
    // By line: the paragraph's own box is as wide as the dialog's body.
    const lines = await dialog
      .getByText(de["settings.signatureChoicePlain"])
      .evaluate((text) => {
        const range = document.createRange();
        range.selectNodeContents(text);
        return [...range.getClientRects()].map(({ top, right }) => ({
          top,
          right,
        }));
      });
    if (close === null) throw new Error("the close button has no box");
    expect(lines.length).toBeGreaterThan(0);
    expect(
      lines.filter(
        ({ top, right }) => top < close.y + close.height && right > close.x,
      ),
    ).toEqual([]);
  });
});

test("the save bar leaves the display name field clear on a phone", async ({
  page,
}) => {
  // Short enough that the bar comes to stand on the field.
  await page.setViewportSize({ width: 390, height: 600 });
  await page.goto("/#/settings/account");
  const field = page.getByRole("textbox", { name: de["settings.displayName"] });
  await expect(field).not.toHaveValue("");
  await field.focus();
  const start = await field.boundingBox();
  await field.fill(`${await field.inputValue()} Junior`);
  const bar = page.getByRole("region", { name: de["saveBar.unsaved"] });
  await expect(bar).toBeVisible();
  const stands = await bar.boundingBox();
  if (start === null || stands === null) throw new Error("a box is missing");
  expect(start.y + start.height).toBeGreaterThan(stands.y);
  await expect
    .poll(async () => {
      const [box, over] = [await field.boundingBox(), await bar.boundingBox()];
      return box && over ? box.y + box.height <= over.y : false;
    })
    .toBe(true);
  expect(await pageOverflow(page)).toEqual([]);
});

test("a chat account's code on Settings → Account meets AA", async ({
  page,
}) => {
  const waiting = {
    network: "whatsapp",
    expires_at: new Date(Date.now() + 8 * 60_000).toISOString(),
  };
  let listed: (typeof waiting)[] = [];
  await page.route("**/v1/me/chat-identities", (route) =>
    route.fulfill({
      json: {
        data: listed,
        company_accounts: [{ network: "whatsapp", label: "+49 30 1234567" }],
      },
    }),
  );
  await page.route("**/v1/me/chat-identities/whatsapp", (route) => {
    listed = [waiting];
    return route.fulfill({ json: { ...waiting, code: "K7M2QX9A" } });
  });
  await page.goto("/#/settings/account");
  const card = page.getByRole("region", { name: de["account.chatGroup"] });
  // The first row, WhatsApp: each row offers the same verb.
  await card
    .getByRole("button", { name: de["account.chatGetCode"] })
    .first()
    .click();
  await expect(card.getByText("K7M2QX9A")).toBeVisible();
  await expect(card.getByText(de["account.chatStatusWaiting"])).toBeVisible();
  expect(await pageOverflow(page)).toEqual([]);
  await expectNoAaViolations(page, "settings/account: a chat code shown");
});
