import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { expectShellRendered } from "./screens";
import { mockApi } from "./seed";
import { pageOverflow } from "./waits";

test.beforeAll(async () => {
  await loadLocale("de");
});

test.beforeEach(async ({ page }) => {
  await mockApi(page);
});

// The bell's centre, in its real popover and in its phone sheet: axe, and every
// control big enough for the pointer it meets.
const NOW = Date.parse("2026-12-11T12:00:00Z");
const CENTRE_NOTICES = [
  {
    id: "n1",
    kind: "approval_pending",
    subject: "Ist boris@customer.example ein Kontakt?",
    created_at: new Date(NOW - 3_600_000).toISOString(),
    counted: true,
    target: { type: "approval", id: "55555555-5555-4555-8555-555555555555" },
  },
  {
    id: "n2",
    kind: "data_task_failed",
    subject: "Hintergrundkorrektur angehalten",
    body: "Nach 5 Fehlversuchen in Folge angehalten.",
    created_at: new Date(NOW - 30 * 3_600_000).toISOString(),
    counted: true,
  },
  {
    id: "n3",
    kind: "lead_sla",
    subject: "Ein Lead wartet auf Antwort",
    created_at: new Date(NOW - 200 * 3_600_000).toISOString(),
    read_at: new Date(NOW - 190 * 3_600_000).toISOString(),
    counted: false,
  },
];

async function openNoticeCentre(page: Page) {
  await page.route(/\/v1\/notices(\?.*)?$/, (route) =>
    route.fulfill({ json: { items: CENTRE_NOTICES, unread_count: 2 } }),
  );
  await page.clock.setFixedTime(new Date(NOW));
  await page.goto("/#/home");
  await expectShellRendered(page);
  await page.getByRole("button", { name: /^Benachrichtigungen, 2/ }).click();
  const heading = page.getByRole("heading", {
    level: 2,
    name: de["notifications.centre"],
  });
  await expect(heading).toBeFocused();
  await expect(page.getByText("Hintergrundkorrektur angehalten")).toBeVisible();
  await settleAnimations(page);
}

// The centre's own controls: its rows, filter, gear, checks and bulk verb. The
// links inside a line of text answer to axe's target-size rule instead.
async function smallestCentreTarget(page: Page, scope: string) {
  return page.locator(scope).evaluate((root) =>
    Math.min(
      ...Array.from(
        root.querySelectorAll<HTMLElement>(
          ".notifrow, .filterpill, .notifbell-tools a, .notifrow-aside button, .notifbell-markall",
        ),
        (control) => {
          const box = control.getBoundingClientRect();
          return Math.min(box.width, box.height);
        },
      ),
    ),
  );
}

test("AC-notification-centre-1: the open centre meets AA and its targets at 1440px", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openNoticeCentre(page);
  expect(
    await smallestCentreTarget(page, ".notifbell-loose"),
  ).toBeGreaterThanOrEqual(24);
  await expectNoAaViolations(page, "notification centre, popover");
  await page.keyboard.press("Escape");
  await expect(page.locator(".notifbell-loose")).toHaveCount(0);
});

test.describe("AC-notification-centre-2: the centre on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("AC-notification-centre-2: the phone sheet fills the screen, meets AA and takes a thumb", async ({
    page,
  }) => {
    await openNoticeCentre(page);
    const sheet = page.getByRole("dialog", {
      name: de["notifications.centre"],
    });
    const box = await sheet.boundingBox();
    expect(box?.width).toBe(390);
    expect(await pageOverflow(page)).toEqual([]);
    expect(
      await smallestCentreTarget(page, "[role=dialog]"),
    ).toBeGreaterThanOrEqual(44);
    await expectNoAaViolations(page, "notification centre, phone sheet");
  });
});
