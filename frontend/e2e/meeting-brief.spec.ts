import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test } from "@playwright/test";
import { de } from "../src/i18n/de";
import type { MessageKey } from "../src/i18n/en";
import { contact360 } from "./mockapi/records";
import { type MockApiOptions, mockApi } from "./seed";

// The meeting brief a rep opens two minutes before a room.
//
// What is asserted here is the part no unit test can see: that the drawer's
// bands stay where a reader can reach them, that nothing runs off the side of a
// phone, and that the preparation a reader must not miss is above the parts
// they can scroll to. jsdom resolves no custom properties and measures no
// boxes, so geometry is only ever provable here.

const DRAWER = ".modal-drawer-wide";

function copy(key: MessageKey): string {
  return de[key];
}

// Reduced motion is emulated BEFORE the page loads, not after: an arrival that
// has already started keeps running, and a box measured mid-fade is a box in a
// place the reader never sees it.
//
// The shell's core mark (.core-rim, .core-glass) is excluded by name. Its only
// motion is a 0.3s opacity transition (margince-core.css) — it cannot move a
// box, so it cannot put a measurement anywhere the reader does not see it, and
// it is still in flight whenever the drawer opens over it. Excluded by NAME
// rather than by widening the check to "some animations are fine", which would
// also excuse a drawer still sliding in.
const AMBIENT = ["core-rim", "core-glass"];

// A CSS transition of one of these properties cannot move a box either: the
// button the reader just pressed is still fading its hover colour off when the
// drawer is already standing, and a measurement taken through that fade is in
// the right place. A transition of anything else — transform, width, inset —
// is exactly what this check exists to catch, so the list is closed.
const PAINT_ONLY = [
  "background-color",
  "border-color",
  "box-shadow",
  "color",
  "filter",
  "opacity",
  "outline-color",
];

async function settleAnimations(page: Page) {
  const running = await page.evaluate(
    ({ ambient, paintOnly }) => {
      const named = (element: Element) =>
        `${element.tagName.toLowerCase()}.${element.className}`;
      const paintsOnly = (animation: Animation) =>
        animation instanceof CSSTransition &&
        paintOnly.includes(animation.transitionProperty);
      return document
        .getAnimations()
        .filter((animation) => animation.playState === "running")
        .filter((animation) => !paintsOnly(animation))
        .map((animation) => {
          const effect = animation.effect;
          return effect instanceof KeyframeEffect &&
            effect.target instanceof Element
            ? named(effect.target)
            : "an element the effect does not name";
        })
        .filter((name) => !ambient.some((mark) => name.includes(mark)));
    },
    { ambient: AMBIENT, paintOnly: PAINT_ONLY },
  );
  expect(
    running,
    "an animation was still running when a box was measured, so the box is where the element passed through rather than where it rests",
  ).toEqual([]);
}

// The no-sideways-scroll check, over every scroller this page has: the
// document, the shell's content column, and the drawer's own lane.
//
// THE SHELL SCROLLER USED TO BE EXCLUDED, and the exclusion said why: the
// meetings tab carried an overflow with no drawer open at all, so measuring it
// here would have failed this spec for a fault the meeting brief could neither
// cause nor fix. That fault is fixed, so the exclusion goes with it — leaving
// it would be a hole in the one check that would notice the fault coming back.
//
// The shell pins `.main` to `overflow: hidden` and gives `.scroll` the page's
// own scrolling, so a header or a card that spills spills into that element
// and the document never grows a pixel. Measuring the document alone is a
// check that cannot fail on the shape this page actually has.
async function pageOverflow(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const scrollers: { name: string; element: Element }[] = [
      { name: "the document", element: document.documentElement },
      ...Array.from(document.querySelectorAll(".scroll")).map((element) => ({
        name: "the shell content scroller (.scroll)",
        element,
      })),
      ...Array.from(document.querySelectorAll(".drawer-body")).map(
        (element) => ({ name: "the drawer's scroll lane", element }),
      ),
    ];
    return scrollers
      .map(({ name, element }) => ({
        name,
        overflow: element.scrollWidth - element.clientWidth,
      }))
      .filter(({ overflow }) => overflow > 0)
      .map(({ name, overflow }) => `${name}: ${overflow}px past the viewport`);
  });
}

async function openBrief(page: Page, options?: MockApiOptions) {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await mockApi(page, options);
  await page.goto("/#/contacts/p-anna/meetings");
  await page
    .getByRole("button", { name: copy("contact.meeting.brief") })
    .click();
  await expect(page.locator(DRAWER)).toBeVisible();
  await settleAnimations(page);
}

// A box, or a failure that names what was missing rather than "null".
async function boxOf(page: Page, selector: string) {
  const box = await page.locator(selector).first().boundingBox();
  expect(box, `${selector} has no box on the page`).not.toBeNull();
  return box as NonNullable<typeof box>;
}

// A panel's heading box. The visibility wait comes first so a missing panel
// fails in seconds and by name, not as a boundingBox timeout.
async function headingBox(page: Page, key: MessageKey) {
  const heading = page.getByRole("heading", { name: copy(key), exact: true });
  await expect(heading).toBeVisible();
  const box = await heading.boundingBox();
  expect(box, `the "${copy(key)}" heading has no box`).not.toBeNull();
  return box as NonNullable<typeof box>;
}

test("AC-meeting-brief-1: a rep opens the brief and meets the ask before the detail", async ({
  page,
}) => {
  await openBrief(page);
  // The brief is titled with the booked meeting the contact read names.
  await expect(
    page.getByRole("heading", { name: contact360.next_meeting.subject }),
  ).toBeVisible();

  // The goal as the headline, then what the meeting is about, then the detail.
  // A reader who stops after the first screen has met both.
  const goal = await headingBox(page, "contact.meeting.goal");
  const about = await headingBox(page, "contact.meeting.about");
  const detail = await headingBox(page, "contact.meeting.what_changed");
  expect(goal.y).toBeLessThan(about.y);
  expect(about.y).toBeLessThan(detail.y);
  await expect(
    page.getByRole("heading", { name: copy("contact.meeting.about") }),
  ).toBeInViewport();
});

test("AC-meeting-brief-2: nothing runs off the side of the page", async ({
  page,
}) => {
  await openBrief(page);
  expect(await pageOverflow(page)).toEqual([]);
});

test("AC-meeting-brief-3: the close control stays reachable through a long brief", async ({
  page,
}) => {
  await openBrief(page);
  const drawer = await boxOf(page, DRAWER);
  await page.locator(".drawer-body").evaluate((el) => {
    el.scrollTop = 2000;
  });
  const head = await boxOf(page, ".drawer-head");
  const foot = await boxOf(page, ".drawer-foot");
  // Both bands are sticky: a reader deep in the brief can still close it and
  // still see which meeting they are reading about.
  expect(head.y).toBeGreaterThanOrEqual(drawer.y - 1);
  expect(foot.y + foot.height).toBeLessThanOrEqual(
    drawer.y + drawer.height + 1,
  );
});

test("AC-meeting-brief-4: the brief is wide enough to prepare in", async ({
  page,
}) => {
  await openBrief(page);
  const drawer = await boxOf(page, DRAWER);
  // The reading drawer's --drawerReadingWidth. A narrower drawer wraps a cited
  // sentence and its receipts into a column too thin to read before a call.
  expect(drawer.width).toBeGreaterThan(600);
});

test("AC-meeting-brief-5: Escape closes the brief and returns the reader", async ({
  page,
}) => {
  await openBrief(page);
  await page.keyboard.press("Escape");
  await expect(page.locator(DRAWER)).toBeHidden();
  await expect(
    page.getByRole("button", { name: copy("contact.meeting.brief") }),
  ).toBeFocused();
});

test.describe("with a preparation plan", () => {
  test("AC-meeting-brief-12: the outcome to earn leads, and the sections stay", async ({
    page,
  }) => {
    await openBrief(page, { meetingBrief: "plan" });
    const about = await headingBox(page, "contact.meeting.about");
    const objective = await headingBox(page, "contact.meeting.objective");
    const commitments = await headingBox(page, "contact.meeting.commitments");
    expect(objective.y).toBeLessThan(about.y);
    // An outline plan ADDS to the brief. The sections a reader already had
    // stay on the page, under the plan rather than in place of it.
    expect(objective.y).toBeLessThan(commitments.y);
    // Background is collapsed until the reader opens it, and then it shows.
    await page.getByText(copy("contact.meeting.background")).click();
    await expect(page.locator(".mb-background")).toBeVisible();
  });
});

test.describe("for a lead reading a teammate's meeting", () => {
  test("AC-meeting-brief-15: the coaching follows the rep's own plan", async ({
    page,
  }) => {
    await openBrief(page, { meetingBrief: "manager" });
    // The lead reads the call plan the rep reads first, then what to coach.
    const objective = await headingBox(page, "contact.meeting.objective");
    const coach = await headingBox(page, "contact.meeting.coach.title");
    expect(objective.y).toBeLessThan(coach.y);
    // It says which view this is: a lead who cannot tell they are reading the
    // manager view cannot tell what their rep is seeing.
    await expect(
      page.getByText(copy("contact.meeting.coach.eyebrow")),
    ).toBeVisible();
  });

  test("AC-meeting-brief-18: the manager view has no accessibility violations", async ({
    page,
  }) => {
    await openBrief(page, { meetingBrief: "manager" });
    expect(await pageOverflow(page)).toEqual([]);
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(results.violations).toEqual([]);
  });
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("AC-meeting-brief-9: the brief is a full-width sheet with nothing cut off", async ({
    page,
  }) => {
    await openBrief(page);
    const drawer = await boxOf(page, DRAWER);
    expect(drawer.width).toBe(390);
    // The three bands pay their own padding on a phone too: a header inset
    // from the sheet's edge reads as a rendering fault.
    const head = await boxOf(page, ".drawer-head");
    expect(head.x).toBe(drawer.x);
    expect(await pageOverflow(page)).toEqual([]);
  });

  test("AC-meeting-brief-14: the preparation plan fits a phone", async ({
    page,
  }) => {
    await openBrief(page, { meetingBrief: "plan" });
    const drawer = await boxOf(page, DRAWER);
    const objective = await boxOf(page, '[data-testid="meeting-headline"]');
    const arc = await boxOf(page, ".mb-line");
    // The headline and the history line stay inside the 390px sheet.
    for (const box of [objective, arc]) {
      expect(box.x).toBeGreaterThanOrEqual(drawer.x);
      expect(box.x + box.width).toBeLessThanOrEqual(drawer.x + drawer.width);
    }
    expect(await pageOverflow(page)).toEqual([]);
  });

  test("AC-meeting-brief-10: the phone brief has no accessibility violations", async ({
    page,
  }) => {
    await openBrief(page);
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(results.violations).toEqual([]);
  });
});

test.describe("in the dark theme", () => {
  test.use({ colorScheme: "dark" });

  test("AC-meeting-brief-11: the brief reads in the dark theme", async ({
    page,
  }) => {
    await openBrief(page);
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(results.violations).toEqual([]);
  });
});
