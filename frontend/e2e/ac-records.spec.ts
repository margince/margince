// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { expect, type Locator, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { hiddenThread, restored } from "../src/testing/hiddenmail.testkit";
import { meFixture } from "../src/testing/mefixture";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import {
  CALLED_CONTACT,
  loggedCall,
  loggedNote,
  PRIMARY_PHONE,
  taskFromCall,
} from "./mockapi/calls";
import { contact360, jonas } from "./mockapi/records";
import { expectShellRendered } from "./screens";
import { anna, mockApi, servePrincipal } from "./seed";
import { openSharedLinks, SHARED_LINK_ROWS } from "./sharedlinks";
import { pageOverflow } from "./waits";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

test("the shared links drawer is worked by the keyboard alone", async ({
  page,
}) => {
  const trigger = await openSharedLinks(page);
  const drawer = page.getByRole("dialog", {
    name: de["analytics.share.listTitle"],
  });
  const closeLinks = drawer.getByRole("button", {
    name: de["analytics.share.revoke"],
  });

  // Focus moved in: onto the drawer itself, which opened while its list was
  // still loading, and from there Tab reaches the first link's Close link.
  const focusInDrawer = () =>
    page.evaluate(
      () => document.activeElement?.closest('[role="dialog"]') !== null,
    );
  expect(await focusInDrawer()).toBe(true);
  await page.keyboard.press("Tab");
  await expect(closeLinks.first()).toBeFocused();
  // Tab walks the other rows and the way out, then comes back round inside.
  for (let press = 0; press < SHARED_LINK_ROWS.length; press += 1) {
    await page.keyboard.press("Tab");
    expect(await focusInDrawer()).toBe(true);
  }
  await page.keyboard.press("Tab");
  await expect(closeLinks.first()).toBeFocused();

  // Close link opens its confirmation, and Escape there leaves the drawer.
  await page.keyboard.press("Enter");
  const confirm = page.getByRole("dialog", {
    name: de["analytics.share.closeTitle"],
  });
  await expect(confirm).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(confirm).toBeHidden();
  await expect(closeLinks.first()).toBeFocused();

  // Escape on the drawer closes it and hands focus back to its trigger.
  await page.keyboard.press("Escape");
  await expect(drawer).toBeHidden();
  await expect(trigger).toBeFocused();
});

// The contact header's access chip, open. Its panel is portalled over the page
// and carries the record's one radio group. Neither the closed-header sweeps
// in ac-a11y.spec.ts nor the chip's own unit suite judges it. This test checks the contrast
// of the sentence and switch, the group's name, and focus landing inside.
// The route answers the contact as shared and owned by the session's own user,
// who may write it: the case that draws the switch.
test.describe("the contact's access panel, open", () => {
  const schemes: readonly ("light" | "dark")[] = ["light", "dark"];
  for (const colorScheme of schemes) {
    test(`no AA violations with it open (${colorScheme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme });
      // A reader who may change it, so the switch is drawn and judged.
      await servePrincipal(
        page,
        meFixture({ allow: { contact: ["read", "update"] } }),
      );
      await page.route("**/contacts/p-anna/360", (route) =>
        route.fulfill({
          json: {
            as_of: "2026-06-20T09:00:00Z",
            contact: {
              ...anna,
              visibility: "workspace",
              owner_id: meFixture().user.id,
            },
            sections_omitted: [],
          },
        }),
      );
      await page.goto("/#/contacts/p-anna");
      await page.waitForLoadState("networkidle");
      await expectShellRendered(page);
      const title = new RegExp(de["recordAccess.contact.title"]);
      const chip = page.getByRole("button", { name: title });
      await chip.click();
      const panel = page.getByRole("region", { name: title });
      await expect(panel).toBeVisible();
      // A press carries focus into the panel, onto its first answer.
      await expect(
        panel.getByRole("radio", { name: de["recordAccess.option.owner"] }),
      ).toBeFocused();
      await expect(
        panel.getByRole("radio", { name: de["recordAccess.option.workspace"] }),
      ).toBeChecked();
      await settleAnimations(page);
      await expectNoAaViolations(
        page,
        `contacts/p-anna access (${colorScheme})`,
      );
      await page.keyboard.press("Escape");
      await expect(panel).toBeHidden();
      await expect(chip).toBeFocused();
    });
  }
});

// On a phone a record's head folds past Overview, so a link to a tab lands on
// its content. A project has one body, so its head never folds.
test.describe("a record tab opened from a link on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  const TABS = [
    { name: "contact", route: "/#/contacts/p-anna/meetings" },
    { name: "company", route: "/#/companies/o-brandt/contacts" },
    { name: "deal", route: "/#/deals/d-fleet?tab=contacts" },
    { name: "lead", route: "/#/leads/l-1/history" },
  ];
  for (const { name, route } of TABS) {
    test(`AC-record-head-phone: a ${name}'s tab starts on the first screen, and the chevron opens the head`, async ({
      page,
    }) => {
      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.goto(route);
      await page.waitForLoadState("networkidle");
      await expectShellRendered(page);
      const chevron = page.getByRole("button", {
        name: de["record.head.details"],
      });
      const details = page.locator(".record-aside");
      await expect(chevron).toHaveAttribute("aria-expanded", "false");
      await expect(details).toBeHidden();
      const contentTop = async () =>
        (await page.locator(".record-split-feed").boundingBox())?.y ??
        Number.POSITIVE_INFINITY;
      expect(await contentTop()).toBeLessThan(844 / 2);
      expect(await pageOverflow(page)).toEqual([]);
      await settleAnimations(page);
      await expectNoAaViolations(page, `${route} (390px, head folded)`);

      await chevron.tap();
      await expect(chevron).toHaveAttribute("aria-expanded", "true");
      await expect(chevron).toBeFocused();
      await expect(details).toBeVisible();
      expect(await pageOverflow(page)).toEqual([]);
      await settleAnimations(page);
      await expectNoAaViolations(page, `${route} (390px, head open)`);

      await chevron.tap();
      await expect(chevron).toHaveAttribute("aria-expanded", "false");
      await expect(details).toBeHidden();
    });

    test(`AC-record-head-phone: Back returns a ${name}'s tab to its place under the head left open`, async ({
      page,
    }) => {
      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.goto(route);
      await page.waitForLoadState("networkidle");
      const chevron = page.getByRole("button", {
        name: de["record.head.details"],
      });
      await chevron.tap();
      const contentTop = () =>
        page
          .locator(".record-split-feed")
          .evaluate((feed) => feed.getBoundingClientRect().top);
      const opened = await contentTop();
      await page.mouse.move(195, 600);
      await page.mouse.wheel(0, 200);
      await expect.poll(contentTop).toBeLessThan(opened - 100);
      const left = await contentTop();

      await page.evaluate(() => {
        globalThis.location.hash = "#/contacts";
      });
      await expect(chevron).toHaveCount(0);
      await page.goBack();
      await expect(chevron).toHaveAttribute("aria-expanded", "true");
      await expect
        .poll(async () => Math.abs((await contentTop()) - left))
        .toBeLessThanOrEqual(1);
    });
  }

  test("AC-record-head-phone: Escape hands focus to the chevron when Back folded the dialog's opener away", async ({
    page,
  }) => {
    // Only a reader who may change the contact is offered its Edit controls.
    await servePrincipal(
      page,
      meFixture({ allow: { contact: ["read", "update"] } }),
    );
    await page.goto("/#/contacts/p-anna/meetings");
    const chevron = page.getByRole("button", {
      name: de["record.head.details"],
    });
    await expect(chevron).toBeVisible();
    await page.evaluate(() => {
      globalThis.location.hash = "#/contacts/p-anna";
    });
    await expect(chevron).toHaveCount(0);
    await page
      .locator(".record-aside")
      .getByRole("button", {
        name: de["record.details.editSection"].replace(
          "{section}",
          de["record.reach.label"],
        ),
      })
      .tap();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();

    await page.goBack();
    await expect(page.locator(".record-aside")).toBeHidden();
    await expect(dialog).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(chevron).toBeFocused();
  });
});

// J and K move a focus ring through the rows, and Enter opens one. On the
// record they walk the list it came from, and Back still leads to that list.
test.describe("a record list worked from the keyboard alone", () => {
  const schemes: readonly ("light" | "dark")[] = ["light", "dark"];
  for (const colorScheme of schemes) {
    test(`rows, then records, with no AA violations (${colorScheme})`, async ({
      page,
    }) => {
      await page.emulateMedia({ colorScheme });
      await page.route(/\/v1\/contacts(\?.*)?$/, (route) =>
        route.fulfill({
          json: {
            data: [anna, jonas],
            page: { next_cursor: null, has_more: false, total: 2 },
          },
        }),
      );
      // The shared 360 answers Anna for any id; Jonas's page needs his own.
      await page.route("**/contacts/p-jonas/360", (route) =>
        route.fulfill({ json: { ...contact360, contact: jonas } }),
      );
      await page.goto("/#/contacts");
      const annaRow = page.getByRole("row", { name: /Anna Weber/ });
      const jonasRow = page.getByRole("row", { name: /Jonas Weiß/ });
      await expect(jonasRow).toBeVisible();

      await page.keyboard.press("j");
      await expect(annaRow).toBeFocused();
      await page.keyboard.press("ArrowDown");
      await expect(jonasRow).toBeFocused();
      await expect(jonasRow).toHaveCSS("outline-style", "solid");
      await expectNoAaViolations(page, `contacts rows (${colorScheme})`);

      await page.keyboard.press("k");
      await page.keyboard.press("Enter");
      const heading = (name: string) =>
        page.getByRole("heading", { level: 1, name, exact: true });
      await expect(heading("Anna Weber")).toBeVisible();
      await page.keyboard.press("j");
      await expect(page).toHaveURL(/#\/contacts\/p-jonas$/);
      await expect(heading("Jonas Weiß")).toBeVisible();
      await expectNoAaViolations(page, `contacts/p-jonas (${colorScheme})`);
      await page.keyboard.press("j");
      await expect(page).toHaveURL(/#\/contacts\/p-jonas$/);
      await page.keyboard.press("k");
      await expect(heading("Anna Weber")).toBeVisible();

      await page.goBack();
      await expect(page).toHaveURL(/#\/contacts(\?|$)/);
    });
  }
});

// An archived contact opens on its row: the server refuses its 360, brief and
// guard. The seeded contact is live, so no sweep in ac-a11y.spec.ts or
// ac.spec.ts reaches this page.
test.describe("an archived contact opens read-only", () => {
  const schemes: readonly ("light" | "dark")[] = ["light", "dark"];
  for (const colorScheme of schemes) {
    test(`row, reason and history, with no AA violations (${colorScheme})`, async ({
      page,
    }) => {
      await page.emulateMedia({ colorScheme });
      await page.route(/\/v1\/contacts\/p-anna$/, (route) =>
        route.fulfill({
          json: {
            ...anna,
            writable: false,
            version: 2,
            archived_at: "2026-06-20T09:00:00Z",
          },
        }),
      );
      await page.route(
        /\/v1\/contacts\/p-anna\/(360|brief|consent\/guard)$/,
        (route) =>
          route.fulfill({
            status: 404,
            json: { status: 404, code: "not_found", title: "Not Found" },
          }),
      );
      await page.route(/\/v1\/records\/contact\/p-anna\/history/, (route) =>
        route.fulfill({
          json: {
            data: [
              {
                id: "h-archive",
                actor_type: "human",
                actor_id: meFixture().user.id,
                actor_name: "Demo Admin",
                action: "archive",
                occurred_at: "2026-06-20T09:00:00Z",
                summary: "Demo Admin archived the record",
                undoable: { undoable: true },
              },
            ],
            page: { has_more: false, next_cursor: null },
          },
        }),
      );
      await page.goto("/#/contacts/p-anna");
      await expect(
        page.getByRole("heading", {
          level: 1,
          name: "Anna Weber",
          exact: true,
        }),
      ).toBeVisible();
      await expect(
        page.getByText(de["contact.rail.archivedReadOnly"]),
      ).toBeVisible();
      await expect(
        page.getByRole("button", { name: de["history.undo.action"] }),
      ).toBeVisible();
      await expect(page.getByText(de["contact.page.notOpened"])).toHaveCount(0);
      await settleAnimations(page);
      await expectNoAaViolations(
        page,
        `contacts/p-anna archived (${colorScheme})`,
      );
    });
  }
});

test.describe("calling a contact", () => {
  const tel = `tel:${PRIMARY_PHONE}`;
  const callVerb = (scope: Page | Locator) =>
    scope.getByRole("link", { name: de["record.verb.call"], exact: true });
  const openMore = (dialog: Locator) =>
    dialog.getByRole("button", { name: de["tasks.more"], exact: true }).click();

  test("the number in the details dials the primary of two numbers", async ({
    page,
  }) => {
    await page.goto(`/#/contacts/${CALLED_CONTACT}`);
    await expectShellRendered(page);
    await expect(
      page.locator(".record-aside").locator(`a[href="${tel}"]`),
    ).toBeVisible();
  });

  test("on the Overview a logged call offers Call back and a note does not", async ({
    page,
  }) => {
    await page.goto(`/#/contacts/${CALLED_CONTACT}`);
    await expectShellRendered(page);
    const call = page
      .getByRole("listitem")
      .filter({ hasText: loggedCall.subject });
    const note = page
      .getByRole("listitem")
      .filter({ hasText: loggedNote.subject });
    await expect(callVerb(call)).toHaveAttribute("href", tel);
    await expect(note).toBeVisible();
    await expect(callVerb(note)).toHaveCount(0);
    await settleAnimations(page);
    await expectNoAaViolations(page, `contacts/${CALLED_CONTACT}`);
  });

  test("on History a logged call offers Call back and a note does not", async ({
    page,
  }) => {
    await page.goto(`/#/contacts/${CALLED_CONTACT}/timeline`);
    await expectShellRendered(page);
    const call = page
      .getByRole("listitem")
      .filter({ hasText: loggedCall.subject });
    const note = page
      .getByRole("listitem")
      .filter({ hasText: loggedNote.subject });
    await expect(callVerb(call)).toHaveAttribute("href", tel);
    await expect(note).toBeVisible();
    await expect(callVerb(note)).toHaveCount(0);
    await settleAnimations(page);
    await expectNoAaViolations(page, `contacts/${CALLED_CONTACT}/timeline`);
  });

  test.describe("a task on the contact, opened from Home", () => {
    test.beforeEach(async ({ page }) => {
      await mockApi(page, { callTasks: true });
    });

    // Home opens a task in the Worklist drawer, beside the list, as its task
    // panel. The Daily lists a task under its Other work fold.
    async function openTask(page: Page, subject: string) {
      await page.goto("/#/home");
      await expectShellRendered(page);
      await page.getByRole("button", { name: de["daily.other.tasks"] }).click();
      const opener = page.getByRole("button", { name: subject, exact: true });
      await opener.click();
      const panel = page.getByRole("dialog").locator(".home-task");
      await expect(
        panel.getByRole("heading", { level: 2, name: subject }),
      ).toBeVisible();
      return { opener, panel };
    }

    test("a reply to a call offers its number, its chats, Copy number and Call, in tab order", async ({
      page,
    }) => {
      const { opener, panel } = await openTask(page, taskFromCall.subject);
      const number = panel.locator(`a[href="${tel}"]`).first();
      const copy = panel.getByRole("button", {
        name: de["task.next.copyNumber"],
        exact: true,
      });
      const call = callVerb(panel);
      await expect(number).toBeVisible();
      await expect(copy).toBeVisible();
      await expect(call).toHaveAttribute("href", tel);
      await settleAnimations(page);
      await expectNoAaViolations(page, "home (task to call open)");

      await panel.locator("a[href], button:not([disabled])").first().focus();
      for (let press = 0; press < 12; press += 1) {
        if (await number.evaluate((node) => node === document.activeElement)) {
          break;
        }
        await page.keyboard.press("Tab");
      }
      await expect(number).toBeFocused();
      for (const app of ["WhatsApp", "Telegram", "Zalo"]) {
        await page.keyboard.press("Tab");
        await expect(
          panel.getByRole("link", {
            name: de["callAction.openChat"].replace("{app}", app),
          }),
        ).toBeFocused();
      }
      await page.keyboard.press("Tab");
      await expect(copy).toBeFocused();
      await page.keyboard.press("Tab");
      await expect(call).toBeFocused();

      // Mail is the other way, kept under More after the call.
      await openMore(panel);
      await expect(
        page.getByRole("button", {
          name: de["task.next.draftEmail"],
          exact: true,
        }),
      ).toBeVisible();
      await page.keyboard.press("Escape");
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(opener).toBeFocused();
    });
  });
});

// Authorize access is reached from an AI tool's redirect, never from the rail,
// so no route list in ac-a11y.spec.ts or ac.spec.ts sweeps it.
test.describe("Authorize access on the sign-in surface", () => {
  const consentAddress = (extra: Record<string, string>) =>
    `/#/oauth-consent?${new URLSearchParams({
      response_type: "code",
      client_id: "https://claude.ai/oauth/mcp-oauth-client-metadata",
      redirect_uri: "https://claude.ai/api/mcp/auth_callback",
      scope: "read",
      code_challenge: "x",
      code_challenge_method: "S256",
      resource: "https://margince.example/mcp",
      state: "s",
      ...extra,
    }).toString()}`;

  test.beforeEach(async ({ page }) => {
    await page.route("**/v1/oauth/consent-request**", (route) =>
      route.fulfill({
        json: {
          client_name: "Claude",
          offline: true,
          scopes: ["read", "draft", "write", "send", "enrich"],
          areas: ["business", "compliance", "own_account"],
        },
      }),
    );
  });

  for (const colorScheme of ["light", "dark"] as const) {
    for (const width of [390, 1440]) {
      test(`the prompt meets AA at ${width}px in ${colorScheme}`, async ({
        page,
      }) => {
        await page.emulateMedia({ colorScheme });
        await page.setViewportSize({ width, height: 900 });
        await page.goto(consentAddress({ consent: "nonce" }));
        await expect(
          page.getByRole("heading", { level: 1, name: de["consent.title"] }),
        ).toBeVisible();
        await expect(page.locator(".auth-wordmark")).toBeVisible();
        await expect(
          page.getByRole("button", {
            name: de["consent.approve"],
            exact: true,
          }),
        ).toBeVisible();
        await settleAnimations(page);
        await expectNoAaViolations(page, `oauth-consent (${colorScheme})`);
        expect(await pageOverflow(page)).toEqual([]);
      });
    }
  }

  test("Deny sits before Authorize on the end edge, and a phone stacks them in the same order", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(consentAddress({ consent: "nonce" }));
    const deny = page.getByRole("button", { name: de["consent.deny"] });
    const authorize = page.getByRole("button", {
      name: de["consent.approve"],
      exact: true,
    });
    const wide = {
      deny: await deny.boundingBox(),
      authorize: await authorize.boundingBox(),
    };
    expect(wide.deny?.x).toBeLessThan(wide.authorize?.x ?? 0);
    expect(wide.deny?.y).toBe(wide.authorize?.y);
    const contentEnd = await page
      .locator(".oauthconsent-pane")
      .evaluate((pane) => {
        const style = getComputedStyle(pane);
        return (
          pane.getBoundingClientRect().right -
          Number.parseFloat(style.borderRightWidth) -
          Number.parseFloat(style.paddingRight)
        );
      });
    expect(
      Math.abs(
        (wide.authorize?.x ?? 0) + (wide.authorize?.width ?? 0) - contentEnd,
      ),
    ).toBeLessThanOrEqual(1);

    await page.setViewportSize({ width: 390, height: 844 });
    const phone = {
      deny: await deny.boundingBox(),
      authorize: await authorize.boundingBox(),
    };
    expect(phone.deny?.y).toBeLessThan(phone.authorize?.y ?? 0);
    expect(phone.authorize?.width).toBe(phone.deny?.width);
  });

  test("the wordmark stays clear of the pane at a tablet width", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 700, height: 800 });
    await page.goto(consentAddress({ consent: "nonce" }));
    await expect(
      page.getByRole("button", { name: de["consent.approve"], exact: true }),
    ).toBeVisible();
    const mark = await page.locator(".auth-wordmark").boundingBox();
    const pane = await page.locator(".oauthconsent-pane").boundingBox();
    expect(pane?.y ?? 0).toBeGreaterThanOrEqual(
      (mark?.y ?? Number.POSITIVE_INFINITY) + (mark?.height ?? 0),
    );
  });

  test("a laptop keeps the pane at the top, beside the wordmark", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(consentAddress({ consent: "nonce" }));
    await expect(
      page.getByRole("radio", { name: de["workArea.mode.all"] }),
    ).toBeVisible();
    const mark = await page.locator(".auth-wordmark").boundingBox();
    const pane = await page.locator(".oauthconsent-pane").boundingBox();
    expect(pane?.y ?? Number.POSITIVE_INFINITY).toBeLessThan(mark?.y ?? 0);
  });

  for (const error of ["invalid_request", "method_off", "stale_consent"]) {
    test(`the ${error} refusal meets AA on the same surface`, async ({
      page,
    }) => {
      await page.setViewportSize({ width: 390, height: 844 });
      await page.goto(consentAddress({ error }));
      await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
      await expect(page.locator(".auth-surface .auth-wordmark")).toBeVisible();
      await settleAnimations(page);
      await expectNoAaViolations(page, `oauth-consent ${error}`);
      expect(await pageOverflow(page)).toEqual([]);
    });
  }
});

for (const colorScheme of ["light", "dark"] as const) {
  test(`a hidden mail on a contact's History says so, restores in place and meets AA (${colorScheme})`, async ({
    page,
  }) => {
    test.skip(!!process.env.BASE_URL, "The hidden thread is a mock fixture.");
    let hidden = true;
    await page.route(/\/v1\/activities\?/, (route) => {
      const asked = new URL(route.request().url()).searchParams;
      if (asked.get("include_hidden") !== "true") return route.fallback();
      return route.fulfill({
        json: {
          data: hidden ? hiddenThread : hiddenThread.map(restored),
          page: { next_cursor: null, has_more: false },
        },
      });
    });
    await page.route("**/v1/activities/threads/*/restore", (route) => {
      hidden = false;
      return route.fulfill({ json: { changed: [], skipped: [] } });
    });
    await page.route("**/v1/capture/hidden-mail*", (route) =>
      route.fulfill({ json: { threads: [], digest: "" } }),
    );
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/#/contacts/${CALLED_CONTACT}/timeline`);
    await expectShellRendered(page);
    await page
      .getByRole("switch", { name: de["timeline.filters.showHidden"] })
      .click();

    const badge = page.getByText(de["hiddenMail.badge"], { exact: true });
    const restore = page.getByRole("button", {
      name: de["hiddenMail.restoreNamed"].replace(
        "{subject}",
        "Re: Renewal terms",
      ),
    });
    await expect(badge).toBeVisible();
    // Hover shows a row's other verbs, and the pointer is nowhere near this one.
    await expect(restore.locator("..")).toHaveCSS("opacity", "1");
    expect(await pageOverflow(page)).toEqual([]);
    await settleAnimations(page);
    await expectNoAaViolations(page, `a hidden mail row (${colorScheme})`);

    await restore.focus();
    await page.keyboard.press("Enter");
    await expect(badge).toHaveCount(0);
    await expect(
      page.locator("li:focus", { hasText: "Re: Renewal terms" }),
    ).toBeVisible();
  });
}
