import { expect, type Page, test } from "@playwright/test";
import { callDeals, mockCallHome, scoredLeads } from "./homeoutcomes";

/**
 * Home by keyboard and screen reader (#14869): five items finished without a
 * pointer, one announcement per finished item, and rows that stay distinct at
 * 200% text. The tester's screen-reader run (walk steps W6 to W9) is not here.
 */

test.use({ locale: "en-US" });

const names = callDeals.map((deal) => deal.name);

test.beforeEach(async ({ page }) => {
  await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
  await page.addInitScript(() => {
    const w = window as unknown as {
      pointerEvents: number;
      spoken: string[];
    };
    w.pointerEvents = 0;
    w.spoken = [];
    for (const type of ["pointerdown", "mousedown", "click"]) {
      document.addEventListener(
        type,
        (event) => {
          // A click that Enter or Space makes has detail 0 and no pointer.
          if (type !== "click" || (event as MouseEvent).detail > 0) {
            w.pointerEvents += 1;
          }
        },
        true,
      );
    }
    // What a screen reader is handed: text that arrives in a live region.
    new MutationObserver(() => {
      for (const live of document.querySelectorAll("output, [aria-live]")) {
        const text = live.textContent?.trim();
        if (text && w.spoken.at(-1) !== text) w.spoken.push(text);
      }
    }).observe(document, {
      subtree: true,
      childList: true,
      characterData: true,
    });
  });
});

const opener = (page: Page) =>
  page.getByRole("button", { name: "Open Worklist", exact: true });

async function openByKeyboard(page: Page) {
  await mockCallHome(page);
  await page.goto("/");
  await opener(page).waitFor();
  await opener(page).focus();
  await page.keyboard.press("Enter");
  const drawer = page.getByRole("dialog");
  await expect(
    drawer.getByRole("heading", { name: names[0], level: 2 }),
  ).toBeVisible();
  return drawer;
}

/** Tabs from where focus is until the named outcome button has it. */
async function tabTo(page: Page, outcome: string) {
  for (let presses = 0; presses < 40; presses++) {
    const onIt = await page.evaluate(
      (want) => document.activeElement?.getAttribute("data-outcome") === want,
      outcome,
    );
    if (onIt) return;
    await page.keyboard.press("Tab");
  }
  throw new Error(`Tab never reached the ${outcome} button`);
}

test("five items finished with the keyboard only, focus on the next item each time", async ({
  page,
}) => {
  const drawer = await openByKeyboard(page);
  for (let done = 0; done < 5; done++) {
    // Focus is already in the drawer: on the item's heading or inside the panel.
    await expect(
      drawer.getByRole("heading", { name: names[done], level: 2 }),
    ).toBeVisible();
    await tabTo(page, "no_answer");
    await page.keyboard.press("Enter");
    // A Focus round holds five rows, so the fifth one ends the round.
    const next = done < 4 ? names[done + 1] : "Round done";
    await expect(
      drawer.getByRole("heading", { name: next, level: 2 }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: next, level: 2 }),
    ).toBeFocused();
  }
  const pointer = await page.evaluate(
    () => (window as unknown as { pointerEvents: number }).pointerEvents,
  );
  expect(pointer).toBe(0);
});

test("each finished item is announced once, with the result and the next buyer", async ({
  page,
}) => {
  await openByKeyboard(page);
  for (let done = 0; done < 3; done++) {
    await tabTo(page, "no_answer");
    await page.keyboard.press("Enter");
    await expect(
      page.getByRole("heading", { name: names[done + 1], level: 2 }),
    ).toBeFocused();
  }
  const spoken = await page.evaluate(
    () => (window as unknown as { spoken: string[] }).spoken,
  );
  expect(spoken).toEqual([
    `No answer: ${names[0]}. Next: ${names[1]}.`,
    `No answer: ${names[1]}. Next: ${names[2]}.`,
    `No answer: ${names[2]}. Next: ${names[3]}.`,
  ]);
});

test("the last item says nothing else is due", async ({ page }) => {
  await mockCallHome(page, { deals: callDeals.slice(0, 1) });
  await page.goto("/");
  await opener(page).focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("dialog").getByRole("heading", { name: names[0], level: 2 }),
  ).toBeVisible();
  await tabTo(page, "no_answer");
  await page.keyboard.press("Enter");
  await expect(page.locator("output")).toHaveText(
    `No answer: ${names[0]}. Nothing else is due now.`,
  );
});

test("after reopening Home the drawer says nothing again and Undo still works by keyboard", async ({
  page,
}) => {
  const fake = await mockCallHome(page, { deals: callDeals.slice(0, 2) });
  await page.goto("/");
  await opener(page).focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("dialog").getByRole("heading", { name: names[0], level: 2 }),
  ).toBeVisible();
  await tabTo(page, "no_answer");
  await page.keyboard.press("Enter");
  await expect(page.locator("output")).toHaveText(
    `No answer: ${names[0]}. Next: ${names[1]}.`,
  );
  await page.reload();
  await page.evaluate(() => {
    (window as unknown as { spoken: string[] }).spoken.length = 0;
  });
  await opener(page).focus();
  await page.keyboard.press("Enter");
  const undo = page.getByRole("button", {
    name: `Undo No answer, ${names[0]}`,
  });
  await expect(undo).toBeVisible();
  const spoken = await page.evaluate(
    () => (window as unknown as { spoken: string[] }).spoken,
  );
  expect(spoken).toEqual([]);
  await undo.focus();
  await page.keyboard.press("Enter");
  await expect(undo).toBeHidden();
  expect(fake.undone).toHaveLength(1);
  await expect(
    page.getByRole("dialog").getByRole("heading", { name: names[0], level: 2 }),
  ).toBeVisible();
});

test("finishing the last deal moves focus to the lead that follows it", async ({
  page,
}) => {
  const early = {
    ...callDeals[0],
    due: {
      at: "2026-12-11T10:00:00Z",
      has_time: true,
      owner: "buyer" as const,
    },
  };
  await mockCallHome(page, { deals: [early], leads: scoredLeads });
  await page.goto("/");
  await opener(page).focus();
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("dialog").getByRole("heading", { name: names[0], level: 2 }),
  ).toBeVisible();
  await tabTo(page, "no_answer");
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("heading", { name: "Hanna Hot", level: 2 }),
  ).toBeFocused();
  await expect(page.locator("output")).toHaveText(
    `No answer: ${names[0]}. Next: Hanna Hot.`,
  );
});
