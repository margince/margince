import { expect, type Locator, type Page, test } from "@playwright/test";
import { MENU_EDGE_GAP } from "../src/design-system/anchored";
import { de } from "../src/i18n/de";
import { worklist } from "./mockapi/work";
import { mockApi } from "./seed";

/**
 * The Worklist drawer's row menu and checkbox in a real browser. happy-dom has
 * no layout and no stacking, so only here can "the panel is on top and its
 * first line takes the press" be asserted. The mock answers GET /worklist only;
 * the disposition write is recorded from the request, not answered.
 */

// A row as GET /v1/worklist returns it for an inbound mail to the reader that
// asks for something and has no reply yet.
const WAITING_ROW = {
  above_next: { comparator: "waiting_days" },
  actions: ["open", "reply"],
  band: "now",
  because: [
    { kind: "buyer_wrote_last" },
    { kind: "waiting_days", value: { days: 0, kind: "days" } },
  ],
  brief_section: "respond_now",
  category: "customer_waiting",
  changed_since_brief: false,
  consequence: "buyer_waits",
  contact: {
    id: "01a16e34-d56e-74e8-b4e8-431c007701d5",
    label: "Sonya Beck",
    touch: {
      last_inbound_at: "2026-10-24T20:39:57+07:00",
      last_outbound_at: null,
    },
  },
  destination: "today",
  dispositions: ["handled", "snooze", "not_sales"],
  email_summary: {
    activity_id: "01a16e36-ef6a-7107-a907-b0a605203cfc",
    attachment_count: 0,
    direction: "inbound",
    display_status: "workspace",
    move: "needs_reply",
    occurred_at: "2026-10-24T19:00:56+07:00",
    preview: "Could you let me know by Friday?",
    request_has_reminder: false,
    subject: "Price list for the pumps",
    version: 2,
  },
  id: "01a16e36-ef6a-7107-a907-b0a605203cfc",
  level: 1,
  move: {
    action: "draft_reply",
    activity_id: "01a16e36-ef6a-7107-a907-b0a605203cfc",
  },
  occurred_at: "2026-10-24T19:00:56+07:00",
  owner: {
    id: "01a16e1f-78d2-770f-825e-0c4a8cc62423",
    kind: "user",
    label: "Demo Admin",
  },
  primary_action: "open",
  source: "customer_waiting",
  subject: { id: "01a16e34-d56e-74e8-b4e8-431c007701d5", type: "contact" },
  title: "Price list for the pumps",
  urgent: true,
};

const WIDTHS = [
  { name: "normal width", wide: "0" },
  { name: "expanded to the window", wide: "1" },
] as const;

async function openQueue(page: Page, wide: string, rowsAbove = 0) {
  await mockApi(page);
  await page.addInitScript((value) => {
    localStorage.setItem("margince.worklist.drawerWide", value);
  }, wide);
  await page.route("**/v1/worklist*", (route) =>
    route.fulfill({
      json: {
        ...worklist,
        queue: [
          ...Array.from({ length: rowsAbove }, (_, at) => ({
            ...WAITING_ROW,
            id: `above-${at}`,
            title: `Row above ${at}`,
            email_summary: undefined,
          })),
          WAITING_ROW,
          ...worklist.queue,
        ],
      },
    }),
  );
  // The full Worklist inside the drawer: Home's own day has no row menu.
  await page.goto("/#/home?queue=1&queue_scope=mine", {
    waitUntil: "networkidle",
  });
  await queueArrived(page);
}

// The drawer slides in and the queue rises inside it, so a box read before
// both end is not its place.
async function queueArrived(page: Page) {
  await page.locator(".worklist-columns").evaluate(async (queue) => {
    const moving = [queue, queue.closest('[role="dialog"]')];
    await Promise.all(
      moving
        .flatMap((box) => box?.getAnimations() ?? [])
        .map((animation) => animation.finished),
    );
  });
}

for (const { name, wide } of WIDTHS) {
  test(`a row menu opens above the drawer and a line runs, ${name}`, {
    tag: wide === "0" ? "@smoke" : [],
  }, async ({ page }) => {
    await openQueue(page, wide);
    const drawer = page.getByRole("dialog");
    const menus = drawer.getByRole("button", { name: /Weitere Aktionen für/ });
    await expect(menus).toHaveCount(2);
    for (let row = 0; row < 2; row++) {
      await menus.nth(row).click();
      const panel = page.locator(".overflow-menu-items:not([hidden])");
      await expect(panel).toHaveCount(1);
      await expect(menus.nth(row)).toHaveAttribute("aria-expanded", "true");
      const covered = await panel.evaluate((element) => {
        const box = element.getBoundingClientRect();
        const top = document.elementFromPoint(
          box.left + box.width / 2,
          box.top + Math.min(20, box.height / 2),
        );
        return {
          onTop: element.contains(top),
          inside: box.top >= 0 && box.bottom <= innerHeight && box.height > 0,
        };
      });
      expect(covered).toEqual({ onTop: true, inside: true });
      await menus.nth(row).click();
      await expect(panel).toHaveCount(0);
    }

    const writes: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "PUT") {
        writes.push(`${request.url()} ${request.postData()}`);
      }
    });
    await menus.first().click();
    await page
      .locator(".overflow-menu-items:not([hidden])")
      .getByRole("button", { name: "Zurückstellen", exact: true })
      .click();
    await expect.poll(() => writes.length).toBe(1);
    expect(writes[0]).toContain("/activities/");
    expect(writes[0]).toContain("/disposition");
    expect(writes[0]).toContain("snooze");
  });
}

// The lines' heights and whether every line is on screen, for the open panel.
function openPanelShape(page: Page) {
  return page
    .locator(".overflow-menu-items:not([hidden])")
    .evaluate((panel) => {
      const box = panel.getBoundingClientRect();
      return {
        lines: [...panel.querySelectorAll(".btn, a[href]")].map((line) =>
          Math.round(line.getBoundingClientRect().height),
        ),
        scrolls: panel.scrollHeight > panel.clientHeight + 1,
        inside: box.top >= 0 && box.bottom <= innerHeight && box.height > 0,
      };
    });
}

// Room below the trigger less than the panel needs, so the panel must open
// upward rather than squeeze its lines into the room below.
test("a row menu with little room below opens upward at full height", async ({
  page,
}) => {
  await openQueue(page, "0", 3);
  const menu = page
    .getByRole("dialog")
    .getByRole("button", { name: /Weitere Aktionen für Price list/ });
  const bottom = await menu.evaluate(
    (trigger) => trigger.getBoundingClientRect().bottom,
  );
  await page.setViewportSize({ width: 1280, height: Math.round(bottom) + 170 });
  await menu.click();
  const shape = await openPanelShape(page);
  expect(shape.lines).toHaveLength(9);
  for (const line of shape.lines) {
    expect(line).toBeGreaterThanOrEqual(30);
  }
  await expect
    .poll(() => openPanelShape(page))
    .toMatchObject({
      scrolls: false,
      inside: true,
    });
});

// No room for the whole menu on either side: the lines keep their height and
// the panel scrolls. Expanded, so the filter chips hold one row whatever the
// fonts: in the narrow drawer they can wrap until the menu fits above the lanes.
test("a row menu taller than the window scrolls instead of squeezing", async ({
  page,
}) => {
  await openQueue(page, "1");
  const menu = page
    .getByRole("dialog")
    .getByRole("button", { name: /Weitere Aktionen für Price list/ });
  await page.setViewportSize({ width: 1280, height: 360 });
  const CLEAR_OF_LANES = 4;
  // The trigger sits CLEAR_OF_LANES below the group's sticky heading, so the
  // click's hit test reaches it and the click does not scroll it elsewhere.
  const placed = await menu.evaluate((trigger, clear) => {
    const body = trigger.closest(".drawer-body");
    const lanes = body?.querySelector(".worklist-lanes");
    const heading = trigger
      .closest(".work-group")
      ?.querySelector(".work-group-head");
    if (!body || !lanes || !heading) {
      throw new Error("the drawer body or its sticky heads are missing");
    }
    const headBottom = () =>
      lanes.getBoundingClientRect().bottom + heading.clientHeight;
    body.scrollTop +=
      trigger.getBoundingClientRect().top - (headBottom() + clear);
    return {
      top: trigger.getBoundingClientRect().top,
      wanted: headBottom() + clear,
    };
  }, CLEAR_OF_LANES);
  expect(Math.abs(placed.top - placed.wanted)).toBeLessThanOrEqual(1);
  await menu.click();
  const room = await menu.evaluate((trigger, gap) => {
    const box = trigger.getBoundingClientRect();
    return {
      top: box.top,
      above: box.top - 2 * gap,
      below: innerHeight - box.bottom - 2 * gap,
    };
  }, MENU_EDGE_GAP);
  expect(room.top).toBe(placed.top);
  const menuHeight = await page
    .locator(".overflow-menu-items:not([hidden])")
    .evaluate((panel) => panel.scrollHeight);
  const shape = await openPanelShape(page);
  for (const line of shape.lines) {
    expect(line).toBeGreaterThanOrEqual(30);
  }
  expect(room.above).toBeLessThan(menuHeight);
  expect(room.below).toBeLessThan(menuHeight);
  expect(shape).toMatchObject({ scrolls: true, inside: true });
});

// The row's title button reaches over the whole row, so its other controls must
// stand above that reach.
async function openTaskRow(page: Page) {
  test.skip(Boolean(process.env.BASE_URL), "reads the mocked queue");
  await mockApi(page);
  await page.route("**/v1/worklist*", (route) =>
    route.fulfill({
      json: {
        ...worklist,
        queue: worklist.queue.map((row) =>
          row.source === "task"
            ? {
                ...row,
                actions: ["complete"],
                version: 1,
                email_summary: WAITING_ROW.email_summary,
              }
            : row,
        ),
      },
    }),
  );
  await page.goto("/#/home?queue=1&queue_scope=mine", {
    waitUntil: "networkidle",
  });
  await queueArrived(page);
  return page.getByRole("dialog", { name: de["brief.queue.title"] });
}

async function pressCentre(page: Page, target: Locator) {
  await target.scrollIntoViewIfNeeded();
  const box = await target.boundingBox();
  if (box === null) throw new Error("the control is not drawn");
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
}

// The strip above a row's first line holds no control.
async function pressPlainRow(page: Page, row: Locator) {
  const box = await row.boundingBox();
  if (box === null) throw new Error("the row is not drawn");
  await page.mouse.click(box.x + box.width / 2, box.y + 4);
}

test("a press on a row's checkbox ticks it, and elsewhere on the row opens the details", async ({
  page,
}) => {
  const drawer = await openTaskRow(page);
  await drawer
    .getByRole("button", { name: de["worklist.bulk.select"], exact: true })
    .click();
  const box = drawer.getByRole("checkbox");
  await pressCentre(page, box);
  await expect(box).toBeChecked();
  await expect(page.getByRole("dialog")).toHaveCount(1);

  await pressPlainRow(page, drawer.locator(".work-row"));
  await expect(page.getByRole("dialog")).toHaveCount(2);
});

test("a press on a row opens the details under reduced motion", async ({
  page,
}) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  const drawer = await openTaskRow(page);
  await pressPlainRow(page, drawer.locator(".work-row"));
  await expect(page.getByRole("dialog")).toHaveCount(2);
});

test("a task's menu opens the email it came from", async ({ page }) => {
  const drawer = await openTaskRow(page);
  const { activity_id } = WAITING_ROW.email_summary;
  await page.route("**/v1/activities/*/email-presentation*", (route) =>
    route.fulfill({
      status: 503,
      contentType: "application/problem+json",
      json: { code: "service_unavailable", status: 503 },
    }),
  );
  const read = page.waitForRequest(
    `**/v1/activities/${activity_id}/email-presentation*`,
    { timeout: 5_000 },
  );
  await drawer.getByRole("button", { name: /Weitere Aktionen für/ }).click();
  await page
    .getByRole("button", { name: de["worklist.pane.openEmail"], exact: true })
    .click();
  await read;
  await expect(page.getByRole("dialog")).toHaveCount(2);
});
