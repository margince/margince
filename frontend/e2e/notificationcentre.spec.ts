import { expect, type Page, test } from "@playwright/test";
import { loadLocale } from "../src/i18n/catalogs";
import { de } from "../src/i18n/de";
import { expectNoAaViolations, settleAnimations } from "./a11y";
import { expectShellRendered } from "./screens";
import { mockApi } from "./seed";
import { pageOverflow } from "./waits";

test.skip(
  Boolean(process.env.BASE_URL),
  "The notices and their answers come from this file's mocks.",
);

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
  await openCentre(page);
}

async function openCentre(page: Page) {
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

// The mock settles and restores the way the server does, one press deep.
async function mockSettleAndUndo(page: Page) {
  let settled = false;
  const undone: string[] = [];
  await page.route(/\/v1\/notices(\?.*)?$/, (route) =>
    route.fulfill({
      json: {
        items: CENTRE_NOTICES.map((row) =>
          settled && row.counted
            ? { ...row, counted: false, read_at: new Date(NOW).toISOString() }
            : row,
        ),
        unread_count: settled ? 0 : 2,
      },
    }),
  );
  await page.route("**/v1/notices/read-all", (route) => {
    settled = true;
    return route.fulfill({ json: { id: "press-1", marked_read_count: 2 } });
  });
  await page.route("**/v1/notices/read-all/*/undo", (route) => {
    settled = false;
    undone.push(new URL(route.request().url()).pathname);
    return route.fulfill({ status: 204 });
  });
  return undone;
}

async function undoFromToast(page: Page, frame: string, target: number) {
  const undone = await mockSettleAndUndo(page);
  await openCentre(page);
  await page.locator(".notifbell-markall").click();

  const toast = page.locator(".toast-region").getByRole("status");
  await expect(toast).toContainText("2 als gelesen markiert");
  await expect(
    page.getByRole("heading", { level: 2, name: de["notifications.centre"] }),
  ).toBeFocused();
  // The pointer rests on the toast, so its clock stops while axe reads it.
  await toast.hover();
  expect(await pageOverflow(page)).toEqual([]);
  await expectNoAaViolations(page, `notification centre, undo over ${frame}`);

  const undo = toast.getByRole("button", { name: de["common.undo"] });
  const box = await undo.boundingBox();
  expect(box?.height).toBeGreaterThanOrEqual(target);

  await undo.click();
  await expect(page.locator(".notifbell-markall")).toBeVisible();
  await expect(page.locator(".notifrow-unread")).toHaveCount(2);
  await expect(toast).toHaveCount(0);
  expect(undone).toEqual(["/v1/notices/read-all/press-1/undo"]);

  await undoByKeyboard(page);
  expect(undone).toHaveLength(2);
}

// More than the stops of the longest centre these cases draw.
const MOST_TABS = 20;

// Tab alone, from the heading that takes focus once the bulk verb is gone.
async function undoByKeyboard(page: Page) {
  await page.locator(".notifbell-markall").press("Enter");
  const heading = page.getByRole("heading", {
    level: 2,
    name: de["notifications.centre"],
  });
  await expect(heading).toBeFocused();
  const undo = page
    .locator(".toast-region")
    .getByRole("button", { name: de["common.undo"] });
  await expect(undo).toBeVisible();
  const focused = () =>
    undo.evaluate((control) => control === document.activeElement);
  for (let press = 0; press < MOST_TABS && !(await focused()); press += 1) {
    await page.keyboard.press("Tab");
  }
  await expect(undo).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator(".notifrow-unread")).toHaveCount(2);
  await expect(heading).toBeVisible();
  await expect(page.locator(".toast-region")).toHaveCount(0);
}

test("AC-notification-centre-3: Undo in the toast leaves the popover open at 1440px", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await undoFromToast(page, "the popover", 24);
});

test.describe("AC-notification-centre-4: undoing on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test("AC-notification-centre-4: the toast stands above the phone sheet, and Undo leaves the sheet open", async ({
    page,
  }) => {
    await undoFromToast(page, "the phone sheet", 44);
  });
});
