import {
  expect,
  type Locator,
  type Page,
  type TestInfo,
} from "@playwright/test";

/**
 * The walk through the new Home and its Worklist drawer (#14857).
 *
 * Each step is one function over a page and an adapter. The reference run
 * (home-reference.spec.ts) drives the click dummy in e2e/reference. A product
 * run supplies its own adapter and runs the same steps. "Look" steps write
 * screenshots to compare side by side and assert only the words. "Behaviour"
 * steps assert. The dummy shows Friday 11 December at 10:12.
 */

/** How a run finds the parts of Home. The steps never use a selector of their own. */
export interface HomeWalkAdapter {
  /** Opens Home at the given size and waits until the Deals section is there. */
  open(page: Page, size: { width: number; height: number }): Promise<void>;
  /** The one line under the greeting that counts the day. */
  summary(page: Page): Locator;
  /** The line above the greeting that says when the day was prepared. */
  prepared(page: Page): Locator;
  /** A main-column section by its heading: Deals, Leads, Other work. */
  section(page: Page, name: HomeSection): Locator;
  /** The count line in a section's header, for example "7 open · €662,000". */
  sectionMeta(page: Page, name: HomeSection): Locator;
  /** Every row a section shows, in order. */
  rows(section: Locator): Locator;
  /** The row whose title is this text in full. */
  row(page: Page, title: string): Locator;
  /** The row's own action buttons. A quiet row has none. */
  rowActions(row: Locator): Locator;
  /** The sentence Margince wrote on the row. */
  sentence(row: Locator): Locator;
  /** Opens a row that has no button: a waiting or scheduled deal. */
  openQuietRow(row: Locator): Promise<void>;
  /** A card in the right column by its heading. */
  railCard(page: Page, name: string): Locator;
  /** The slide-out Worklist. */
  drawer(page: Page): Locator;
  /** Every item of the drawer's queue, in order. */
  queue(drawer: Locator): Locator;
  /** The selected item's detail in the drawer. */
  detail(drawer: Locator): Locator;
  /** The labelled group of outcome buttons in the detail. */
  outcomeGroup(detail: Locator, label: string): Locator;
  /** A free-text field of a step in the detail, by its accessible name. */
  field(detail: Locator, name: string): Locator;
  /** The element holding Home's main column and right column, without the shell. */
  content(page: Page): Locator;
  /** The look the product has of its own: its sentence's face and its main action's height. */
  look?: { serif: RegExp; mainHeight: number };
  /** The words of the run's language. A run without them reads English, as the dummy does. */
  words?: HomeWalkWords;
}

/** The words a walk step reads on the screen, in the language of the run. */
export interface HomeWalkWords {
  /** The five state filters and "All", as the filter buttons name them. */
  states: {
    all: string;
    actNow: string;
    suggested: string;
    review: string;
    scheduled: string;
    waiting: string;
  };
  /** The Deals header for seven open deals worth 662,000 euros. */
  dealsMeta: RegExp;
  /** The call control of a buyer, by the buyer's first name. */
  call(firstName: string): RegExp;
  /** The "Open Worklist" button. */
  workThrough: RegExp;
}

const englishWords: HomeWalkWords = {
  states: {
    all: "All",
    actNow: "Act now",
    suggested: "Suggested",
    review: "Review",
    scheduled: "Scheduled",
    waiting: "Waiting",
  },
  dealsMeta: /^7 open( deals)? · €662,000(\.00)?$/,
  call: (firstName) => new RegExp(`^Call ${firstName}`),
  workThrough: /^Open Worklist$/,
};

export type HomeSection = "Deals" | "Leads" | "Other work";

export interface HomeWalkStep {
  id: string;
  kind: "look" | "behaviour";
  title: string;
  run(page: Page, a: HomeWalkAdapter, info: TestInfo): Promise<void>;
}

/** The three widths every look step is captured at. */
export const lookSizes = [
  { width: 1440, height: 900 },
  { width: 1280, height: 800 },
  { width: 390, height: 844 },
] as const;

const desktop = lookSizes[0];

/** The text sizes and button heights the screen may use (W23). */
export const textSizes = [12, 14, 16, 20, 24, 32];

async function shoot(
  page: Page,
  info: TestInfo,
  step: string,
  size: { width: number; height: number },
) {
  await page.screenshot({
    path: info.outputPath(`${step}-${size.width}x${size.height}.png`),
    fullPage: true,
  });
}

/** The four walk deals that carry a proposed action. */
export const proposedDeals = [
  "Nordwind pilot",
  "Kessler lenses",
  "Peltier audit",
  "Ostra rollout",
];

/** Opens Home and checks the Deals header and its state filters (W2). */
export async function expectDealsHeader(page: Page, a: HomeWalkAdapter) {
  const words = a.words ?? englishWords;
  await a.open(page, desktop);
  await expect(a.sectionMeta(page, "Deals")).toHaveText(words.dealsMeta);
  const deals = a.section(page, "Deals");
  for (const label of [
    `${words.states.all} 7`,
    `${words.states.actNow} 2`,
    `${words.states.suggested} 1`,
    `${words.states.review} 1`,
    `${words.states.scheduled} 1`,
    `${words.states.waiting} 2`,
  ]) {
    await expect(
      deals.getByRole("button", { name: label, exact: true }),
    ).toBeVisible();
  }
}

/** Captures the Deals section at every look size (W2). */
export async function shootDeals(
  page: Page,
  a: HomeWalkAdapter,
  info: TestInfo,
) {
  for (const size of lookSizes) {
    await a.open(page, size);
    await a.section(page, "Deals").scrollIntoViewIfNeeded();
    await shoot(page, info, "W2", size);
  }
}

/** Opens the drawer from the "Open Worklist" button and returns it. */
async function openDrawer(page: Page, a: HomeWalkAdapter): Promise<Locator> {
  await page
    .getByRole("button", { name: (a.words ?? englishWords).workThrough })
    .first()
    .click();
  const drawer = a.drawer(page);
  await expect(drawer).toBeInViewport();
  return drawer;
}

async function select(
  drawer: Locator,
  a: HomeWalkAdapter,
  title: string,
): Promise<Locator> {
  await a.queue(drawer).filter({ hasText: title }).click();
  const detail = a.detail(drawer);
  await expect(detail.getByRole("heading", { name: title })).toBeVisible();
  return detail;
}

async function outcome(detail: Locator, a: HomeWalkAdapter, ...path: string[]) {
  await a
    .outcomeGroup(detail, "Outcome")
    .getByRole("button", { name: path[0], exact: true })
    .click();
  for (const next of path.slice(1)) {
    await detail.getByRole("button", { name: next, exact: true }).click();
  }
}

async function closeDrawer(page: Page, a: HomeWalkAdapter) {
  await page.keyboard.press("Escape");
  await expect(a.drawer(page)).not.toBeInViewport();
}

async function filterBy(page: Page, a: HomeWalkAdapter, label: RegExp) {
  await a.section(page, "Deals").getByRole("button", { name: label }).click();
}

const summary11 =
  "3 deals, 4 leads and 3 other items due Suggested call · Felix Peltier (Peltier)";

const queueOrder = [
  "Priya Nair",
  "Nordwind pilot",
  "Jonas Weber",
  "Kessler lenses",
  "Peltier audit",
  "Ostra rollout",
  "Erik Sand",
  "Lena Brandt",
  "12 contact pairs look like the same person",
  "Contract walkthrough with Grace Okafor",
  "Send the Q4 numbers to Anna",
];

export const homeWalk: HomeWalkStep[] = [
  {
    id: "W1",
    kind: "look",
    title:
      "Home has one meta line, one count sentence, two buttons and three sections",
    async run(page, a, info) {
      for (const size of lookSizes) {
        await a.open(page, size);
        await expect(a.prepared(page)).toContainText(
          "Prepared at 05:54 · 2 new since",
        );
        await expect(a.summary(page)).toHaveText(summary11);
        await expect(
          page.getByRole("button", { name: "New task", exact: true }),
        ).toBeVisible();
        await expect(
          page.getByRole("button", { name: "Open Worklist", exact: true }),
        ).toBeVisible();
        for (const name of ["Deals", "Leads", "Other work"] as const) {
          await expect(a.section(page, name)).toBeVisible();
        }
        for (const name of [
          "Today",
          "Numbers",
          "Done for you",
          "Customer payments",
        ]) {
          await expect(a.railCard(page, name)).toBeVisible();
        }
        await shoot(page, info, "W1", size);
      }
    },
  },
  {
    id: "W2",
    kind: "look",
    title:
      "Deals: header, filters, full rows with one button, quiet rows without",
    async run(page, a, info) {
      await expectDealsHeader(page, a);
      for (const title of proposedDeals) {
        await expect(a.rowActions(a.row(page, title))).toHaveCount(1);
      }
      for (const title of [
        "Tavola kickoff",
        "Halden framework",
        "Castell renewal",
      ]) {
        await expect(a.rowActions(a.row(page, title))).toHaveCount(0);
      }
      await shootDeals(page, a, info);
    },
  },
  {
    id: "W3",
    kind: "behaviour",
    title: "Each state filter shows as many rows as it counts",
    async run(page, a) {
      const { states } = a.words ?? englishWords;
      await a.open(page, desktop);
      const deals = a.section(page, "Deals");
      for (const [label, n] of [
        [states.actNow, 2],
        [states.suggested, 1],
        [states.review, 1],
        [states.scheduled, 1],
        [states.waiting, 2],
        [states.all, 7],
      ] as const) {
        await filterBy(page, a, new RegExp(`^${label} ${n}$`));
        await expect(a.rows(deals)).toHaveCount(n);
      }
    },
  },
  {
    id: "W4",
    kind: "behaviour",
    title: "A waiting row opens read-only with the buyer's words",
    async run(page, a) {
      await a.open(page, desktop);
      await a.openQuietRow(a.row(page, "Castell renewal"));
      const detail = a.detail(a.drawer(page));
      await expect(detail).toContainText(
        "Ruth Castell asked for contact after Monday’s procurement meeting.",
      );
      await expect(detail).toContainText("Ruth wrote");
      await expect(detail).toContainText(
        "Please get in touch after our procurement meeting on Monday.",
      );
      await expect(
        detail.getByRole("button", { name: /^(Call|Send|Done|Reached|Open)/ }),
      ).toHaveCount(0);
      await expect(detail.getByRole("link", { name: /^Call/ })).toHaveCount(0);
    },
  },
  {
    id: "W5",
    kind: "look",
    title:
      "Leads: the first reply due leads, a timed call beats untimed hot leads, the rest folds",
    async run(page, a, info) {
      await a.open(page, desktop);
      await expect(a.sectionMeta(page, "Leads")).toHaveText(
        "12 open · 1 first reply due",
      );
      const leads = a.section(page, "Leads");
      const rows = a.rows(leads);
      await expect(rows).toHaveCount(4);
      for (const [i, title] of [
        "Priya Nair",
        "Jonas Weber",
        "Erik Sand",
        "Lena Brandt",
      ].entries()) {
        await expect(rows.nth(i)).toContainText(title);
      }
      await expect(leads).toContainText("8 more leads, next due Mon 14 Dec");
      for (const title of ["Priya Nair", "Jonas Weber"]) {
        const row = a.row(page, title);
        await expect(
          row.getByRole("img", { name: /^(Hot|Warm|Cold)$/ }),
        ).toHaveCount(1);
        await expect(row).not.toHaveText(/\b(Hot|Warm|Cold)\b/);
      }
      for (const size of lookSizes) {
        await a.open(page, size);
        await a.section(page, "Leads").scrollIntoViewIfNeeded();
        await shoot(page, info, "W5", size);
      }
    },
  },
  {
    id: "W6",
    kind: "behaviour",
    title: "Open Worklist opens the drawer with the queue in deadline order",
    async run(page, a, info) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      await expect(
        drawer.getByRole("button", { name: /^Today\s*11$/ }),
      ).toBeVisible();
      await expect(
        drawer.getByRole("button", { name: /^Decisions\s*1$/ }),
      ).toBeVisible();
      await expect(
        drawer.getByRole("button", { name: /^System\s*1$/ }),
      ).toBeVisible();
      const queue = a.queue(drawer);
      await expect(queue).toHaveCount(queueOrder.length);
      for (const [i, title] of queueOrder.entries()) {
        await expect(queue.nth(i)).toContainText(title);
      }
      for (const title of [
        "Castell renewal",
        "Halden framework",
        "Tavola kickoff",
      ]) {
        await expect(queue.filter({ hasText: title })).toHaveCount(0);
      }
      const nordwind = queue.filter({ hasText: "Nordwind pilot" });
      await expect(nordwind).toContainText("11:00");
      await expect(nordwind).not.toContainText("€");
      await shoot(page, info, "W6", desktop);
    },
  },
  {
    id: "W7",
    kind: "behaviour",
    title:
      "Enter in a draft sends nothing; Send removes the item and counts drop",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      const detail = a.detail(drawer);
      await expect(
        detail.getByRole("heading", { name: "Priya Nair" }),
      ).toBeVisible();
      await detail
        .getByRole("button", { name: "Edit draft", exact: true })
        .click();
      await page.keyboard.type(" Thanks");
      await page.keyboard.press("Enter");
      await expect(a.queue(drawer)).toHaveCount(11);
      await expect(
        detail.getByRole("heading", { name: "Priya Nair" }),
      ).toBeVisible();
      await detail
        .getByRole("button", { name: "Send reply", exact: true })
        .click();
      await expect(a.queue(drawer)).toHaveCount(10);
      await expect(
        a.queue(drawer).filter({ hasText: "Priya Nair" }),
      ).toHaveCount(0);
      await expect(
        detail.getByRole("heading", { name: "Nordwind pilot" }),
      ).toBeVisible();
      await expect(
        drawer.getByRole("button", { name: /^Today\s*10$/ }),
      ).toBeVisible();
      await closeDrawer(page, a);
      await expect(a.summary(page)).toHaveText(
        "3 deals, 3 leads and 3 other items due Suggested call · Felix Peltier (Peltier)",
      );
      await expect(
        page.getByRole("button", { name: "Open Worklist", exact: true }),
      ).toBeVisible();
      await expect(a.sectionMeta(page, "Leads")).toHaveText("12 open");
      const logged = a.railCard(page, "Logged today");
      await expect(logged).toContainText("Priya Nair");
      await expect(logged).toContainText("Sent");
      await expect(logged.getByRole("button", { name: "Undo" })).toHaveCount(0);
      const priya = a.row(page, "Priya Nair");
      await expect(a.sentence(priya)).toHaveText(
        "Reply sent in time. Waiting for an answer.",
      );
      await expect(a.rowActions(priya)).toHaveCount(0);
    },
  },
  {
    id: "W8",
    kind: "behaviour",
    title:
      "An Act now deal shows the buyer's ask, words, call control and the Outcome group",
    async run(page, a) {
      await a.open(page, desktop);
      const detail = await select(
        await openDrawer(page, a),
        a,
        "Nordwind pilot",
      );
      await expect(detail).toContainText("Act now");
      await expect(detail).toContainText("Mira asked: before 11:00");
      await expect(detail).toContainText(
        "Mira Vogel asked for a call before 11:00.",
      );
      await expect(detail).toContainText("Mira wrote");
      await expect(detail).toContainText("Can you call me before 11?");
      await expect(detail).toContainText("Email from Mira Vogel · today 08:40");
      await expect(
        detail.getByRole("link", { name: /Call Mira.*\+49 151 5550 0198/ }),
      ).toHaveCount(1);
      const group = a.outcomeGroup(detail, "Outcome");
      for (const name of [
        "Reached",
        "No answer",
        "Voicemail",
        "Call back later",
        "Wrong person",
      ]) {
        await expect(
          group.getByRole("button", { name, exact: true }),
        ).toBeVisible();
      }
    },
  },
  {
    id: "W9",
    kind: "behaviour",
    title:
      "No answer moves the deal to Waiting with the next try inside the buyer's window",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      const detail = await select(drawer, a, "Nordwind pilot");
      await outcome(detail, a, "No answer");
      await expect(
        a.queue(drawer).filter({ hasText: "Nordwind pilot" }),
      ).toHaveCount(0);
      await expect(
        detail.getByRole("heading", { name: "Jonas Weber" }),
      ).toBeVisible();
      await closeDrawer(page, a);
      await expect(
        a
          .section(page, "Deals")
          .getByRole("button", { name: "Waiting 3", exact: true }),
      ).toBeVisible();
      await expect(a.sentence(a.row(page, "Nordwind pilot"))).toHaveText(
        "No answer on the 1st try. Next try today 10:40.",
      );
      const logged = a.railCard(page, "Logged today");
      await expect(logged).toContainText("Nordwind pilot");
      await expect(logged.getByRole("button", { name: "Undo" })).toHaveCount(1);
    },
  },
  {
    id: "W10",
    kind: "behaviour",
    title: "Reached, Meeting booked on a later day makes the deal Scheduled",
    async run(page, a) {
      await a.open(page, desktop);
      const detail = await select(
        await openDrawer(page, a),
        a,
        "Nordwind pilot",
      );
      await outcome(detail, a, "Reached", "Meeting booked");
      await expect(
        detail.getByRole("button", { name: /^(Today|Mon|Tue)/ }),
      ).toHaveCount(3);
      await detail
        .getByRole("button", { name: "Mon 14 Dec 10:00", exact: true })
        .click();
      await closeDrawer(page, a);
      await expect(
        a
          .section(page, "Deals")
          .getByRole("button", { name: "Scheduled 2", exact: true }),
      ).toBeVisible();
      await expect(a.row(page, "Nordwind pilot")).toContainText(
        "Mon 14 Dec 10:00",
      );
    },
  },
  {
    id: "W11",
    kind: "behaviour",
    title:
      "A follow-up due today keeps Act now with a Done control; Done moves it to Waiting",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      const detail = await select(drawer, a, "Nordwind pilot");
      await outcome(detail, a, "Reached", "Follow-up set");
      await a.field(detail, "What was agreed").fill("Send the signing copy");
      await a.field(detail, "By when, day and time").fill("14:00");
      await detail.getByRole("button", { name: "Save", exact: true }).click();
      await expect(detail).toContainText("Send the signing copy");
      await expect(detail).toContainText("today 14:00");
      await expect(
        a.queue(drawer).filter({ hasText: "Nordwind pilot" }),
      ).toContainText("14:00");
      await detail.getByRole("button", { name: "Done", exact: true }).click();
      await closeDrawer(page, a);
      await expect(
        a
          .section(page, "Deals")
          .getByRole("button", { name: "Waiting 3", exact: true }),
      ).toBeVisible();
    },
  },
  {
    id: "W12",
    kind: "behaviour",
    title:
      "Tomorrow is stored as a date and schedules the deal; an unreadable time is refused",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      let detail = await select(drawer, a, "Nordwind pilot");
      await outcome(detail, a, "Reached", "Follow-up set");
      await a.field(detail, "What was agreed").fill("Send the signing copy");
      await a.field(detail, "By when, day and time").fill("Tomorrow 10:00");
      await detail.getByRole("button", { name: "Save", exact: true }).click();
      detail = await select(drawer, a, "Peltier audit");
      await outcome(detail, a, "Reached", "Follow-up set");
      const when = a.field(detail, "By when, day and time");
      await when.fill("soon");
      await detail.getByRole("button", { name: "Save", exact: true }).click();
      await expect(when).toHaveAttribute("aria-invalid", "true");
      await expect(
        a.queue(drawer).filter({ hasText: "Peltier audit" }),
      ).toHaveCount(1);
      await closeDrawer(page, a);
      const nordwind = a.row(page, "Nordwind pilot");
      await expect(nordwind).toContainText("Sat 12 Dec 10:00");
      await expect(a.sentence(nordwind)).toContainText("send the signing copy");
      await expect(
        a
          .section(page, "Deals")
          .getByRole("button", { name: "Scheduled 2", exact: true }),
      ).toBeVisible();
    },
  },
  {
    id: "W13",
    kind: "behaviour",
    title:
      "Call back later today keeps Act now with the call; on a later day it schedules",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      let detail = await select(drawer, a, "Nordwind pilot");
      await outcome(detail, a, "Call back later", "Today 15:00");
      detail = await select(drawer, a, "Nordwind pilot");
      await expect(detail).toContainText("today 15:00");
      await expect(
        detail.getByRole("link", { name: /^Call Mira/ }),
      ).toHaveCount(1);
      detail = await select(drawer, a, "Peltier audit");
      await outcome(detail, a, "Call back later", "Mon 14 Dec 10:00");
      await closeDrawer(page, a);
      const deals = a.section(page, "Deals");
      await expect(
        deals.getByRole("button", { name: "Act now 2", exact: true }),
      ).toBeVisible();
      await expect(
        deals.getByRole("button", { name: "Scheduled 2", exact: true }),
      ).toBeVisible();
    },
  },
  {
    id: "W14",
    kind: "behaviour",
    title:
      "Wrong person offers the company's other contacts and switches the row",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      const detail = await select(drawer, a, "Nordwind pilot");
      await outcome(detail, a, "Wrong person");
      await expect(detail).toContainText("Right contact");
      await expect(
        detail.getByRole("button", {
          name: "Sara Lind · Operations",
          exact: true,
        }),
      ).toBeVisible();
      await detail
        .getByRole("button", { name: "Jan Holt · CFO", exact: true })
        .click();
      await select(drawer, a, "Nordwind pilot");
      await expect(detail).toContainText("Jan Holt, CFO, is the contact now.");
      await expect(detail.getByRole("link", { name: /^Call Jan/ })).toHaveCount(
        1,
      );
    },
  },
  {
    id: "W15",
    kind: "behaviour",
    title: "Not interested asks before closing a deal and closes a lead",
    async run(page, a) {
      await a.open(page, desktop);
      const drawer = await openDrawer(page, a);
      let detail = await select(drawer, a, "Nordwind pilot");
      await outcome(detail, a, "Reached", "Not interested");
      await expect(
        detail.getByRole("button", { name: "Close as lost", exact: true }),
      ).toBeVisible();
      await expect(
        detail.getByRole("button", { name: "Keep open", exact: true }),
      ).toBeVisible();
      await expect(
        a.queue(drawer).filter({ hasText: "Nordwind pilot" }),
      ).toHaveCount(1);
      detail = await select(drawer, a, "Erik Sand");
      await outcome(detail, a, "Reached", "Not interested");
      await expect(
        a.queue(drawer).filter({ hasText: "Erik Sand" }),
      ).toHaveCount(0);
      await closeDrawer(page, a);
      await expect(a.sectionMeta(page, "Leads")).toContainText("11 open");
      await expect(
        a
          .section(page, "Deals")
          .getByRole("button", { name: "All 7", exact: true }),
      ).toBeVisible();
    },
  },
  {
    id: "W16",
    kind: "behaviour",
    title:
      "The Suggested deal shows two pieces of evidence, the call and the Outcome group",
    async run(page, a) {
      await a.open(page, desktop);
      const detail = await select(
        await openDrawer(page, a),
        a,
        "Peltier audit",
      );
      await expect(detail).toContainText("Suggested");
      await expect(detail).toContainText("Margince suggests: this morning");
      await expect(detail).toContainText("Felix said and wrote");
      await expect(detail).toContainText("In the call:");
      await expect(detail).toContainText("By email:");
      await expect(
        detail.getByRole("link", { name: /^Call Felix/ }),
      ).toHaveCount(1);
      await expect(
        a.outcomeGroup(detail, "Outcome").getByRole("button"),
      ).toHaveCount(5);
    },
  },
  {
    id: "W17",
    kind: "behaviour",
    title: "Not right asks for one of four reasons",
    async run(page, a) {
      await a.open(page, desktop);
      const detail = await select(
        await openDrawer(page, a),
        a,
        "Peltier audit",
      );
      await detail
        .getByRole("button", { name: "Not right", exact: true })
        .click();
      for (const name of [
        "Wrong person",
        "Already done",
        "Too early",
        "Not a request",
      ]) {
        await expect(
          detail.getByRole("button", { name, exact: true }),
        ).toBeVisible();
      }
    },
  },
  {
    id: "W18",
    kind: "behaviour",
    title: "Done on a task drops the counts; Undo restores the row in place",
    async run(page, a) {
      await a.open(page, desktop);
      const other = a.section(page, "Other work");
      const titles = [
        "12 contact pairs look like the same person",
        "Contract walkthrough with Grace Okafor",
        "Send the Q4 numbers to Anna",
        "Prepare Thursday’s partner call",
      ];
      await expect(a.rows(other)).toHaveCount(4);
      await a
        .rowActions(a.row(page, "Send the Q4 numbers to Anna"))
        .getByText("Done", { exact: true })
        .click();
      await expect(a.rows(other)).toHaveCount(3);
      await expect(a.sectionMeta(page, "Other work")).toHaveText("2 for today");
      await expect(
        page.getByRole("button", { name: "Open Worklist", exact: true }),
      ).toBeVisible();
      await a
        .railCard(page, "Logged today")
        .getByRole("button", { name: "Undo" })
        .click();
      await expect(a.rows(other)).toHaveCount(4);
      for (const [i, title] of titles.entries()) {
        await expect(a.rows(other).nth(i)).toContainText(title);
      }
      await expect(a.summary(page)).toHaveText(summary11);
    },
  },
  {
    id: "W19",
    kind: "behaviour",
    title: "Undoing the older of two outcomes keeps the newer",
    async run(page, a) {
      await a.open(page, desktop);
      await a
        .rowActions(a.row(page, "Send the Q4 numbers to Anna"))
        .getByText("Done", { exact: true })
        .click();
      await a
        .rowActions(a.row(page, "Contract walkthrough with Grace Okafor"))
        .getByText("It happened", { exact: true })
        .click();
      const logged = a.railCard(page, "Logged today");
      await expect(logged.getByRole("button", { name: "Undo" })).toHaveCount(2);
      await logged.getByRole("button", { name: "Undo" }).nth(1).click();
      const other = a.section(page, "Other work");
      await expect(other).toContainText("Send the Q4 numbers to Anna");
      await expect(
        a
          .rows(other)
          .filter({ hasText: "Contract walkthrough with Grace Okafor" }),
      ).toHaveCount(0);
    },
  },
  {
    id: "W20",
    kind: "behaviour",
    title: "Review and Show open their content and change no count",
    async run(page, a) {
      await a.open(page, desktop);
      await a
        .rowActions(a.row(page, "12 contact pairs look like the same person"))
        .getByText("Review", { exact: true })
        .click();
      await expect(a.detail(a.drawer(page))).toContainText(
        "Merging them cannot be undone later.",
      );
      await closeDrawer(page, a);
      await a
        .section(page, "Other work")
        .getByRole("button", { name: /1 system issue/ })
        .click();
      await expect(a.drawer(page)).toContainText(
        "Accounting sync is stale since 9 Dec",
      );
      await closeDrawer(page, a);
      await expect(a.summary(page)).toHaveText(summary11);
      await expect(
        page.getByRole("button", { name: "Open Worklist", exact: true }),
      ).toBeVisible();
    },
  },
  {
    id: "W21",
    kind: "behaviour",
    title:
      "Arrows move in the queue, Esc closes and focus returns to the opener",
    async run(page, a) {
      await a.open(page, desktop);
      const opener = page.getByRole("button", {
        name: "Open Worklist",
        exact: true,
      });
      const drawer = await openDrawer(page, a);
      const detail = a.detail(drawer);
      await expect(
        detail.getByRole("heading", { name: "Priya Nair" }),
      ).toBeVisible();
      await page.keyboard.press("ArrowDown");
      await expect(
        detail.getByRole("heading", { name: "Nordwind pilot" }),
      ).toBeVisible();
      await page.keyboard.press("ArrowDown");
      await expect(
        detail.getByRole("heading", { name: "Jonas Weber" }),
      ).toBeVisible();
      await page.keyboard.press("ArrowUp");
      await expect(
        detail.getByRole("heading", { name: "Nordwind pilot" }),
      ).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(drawer).not.toBeInViewport();
      await expect(opener).toBeFocused();
    },
  },
  {
    id: "W22",
    kind: "look",
    title:
      "Phone: stacked, no sideways scroll, no amount or score on rows, drawer in two steps",
    async run(page, a, info) {
      const phone = lookSizes[2];
      await a.open(page, phone);
      const wide = await page.evaluate(
        () =>
          document.documentElement.scrollWidth -
          document.documentElement.clientWidth,
      );
      expect(wide).toBeLessThanOrEqual(0);
      const nordwind = a.row(page, "Nordwind pilot");
      await expect(nordwind.getByText("€184,000")).toBeHidden();
      await expect(
        nordwind.getByRole("img", { name: /^(Hot|Warm|Cold)$/ }),
      ).toBeHidden();
      await shoot(page, info, "W22-home", phone);
      const drawer = await openDrawer(page, a);
      const box = await drawer.boundingBox();
      expect(box?.width).toBe(phone.width);
      await expect(a.queue(drawer).first()).toBeVisible();
      await a.queue(drawer).filter({ hasText: "Nordwind pilot" }).click();
      await expect(
        a.detail(drawer).getByRole("heading", { name: "Nordwind pilot" }),
      ).toBeVisible();
      await expect(a.queue(drawer).first()).toBeHidden();
      await shoot(page, info, "W22-drawer", phone);
    },
  },
  {
    id: "W23",
    kind: "look",
    title: "Six text sizes, one button height, Margince's sentences in serif",
    async run(page, a, info) {
      await a.open(page, desktop);
      const sizes = await a.content(page).evaluate((root) => {
        const seen = new Set<number>();
        const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
        for (let node = walker.nextNode(); node; node = walker.nextNode()) {
          const el = node.parentElement;
          if (!el || !node.textContent?.trim() || !el.checkVisibility())
            continue;
          // The bubble sets one type of its own wherever it stands.
          if (el.closest("[data-voice]")) continue;
          seen.add(Number.parseFloat(getComputedStyle(el).fontSize));
        }
        return [...seen].sort((x, y) => x - y);
      });
      expect(sizes.filter((s) => !textSizes.includes(s))).toEqual([]);
      const buttonHeights = await a
        .content(page)
        .evaluate((root) =>
          [...root.querySelectorAll<HTMLElement>("button, a[href^='tel:']")]
            .filter(
              (b) =>
                b.checkVisibility() &&
                getComputedStyle(b).borderLeftStyle !== "none",
            )
            .map((b) => Math.round(b.getBoundingClientRect().height)),
        );
      expect(buttonHeights.filter((h) => h !== 32)).toEqual([]);
      const sentence = a.sentence(a.row(page, "Nordwind pilot"));
      const title = a
        .row(page, "Nordwind pilot")
        .getByText("Nordwind pilot", { exact: true });
      const { serif, mainHeight } = a.look ?? { serif: /Aleo/, mainHeight: 32 };
      // In the product the words inside the sentence carry the paper's face.
      const spoken = sentence.or(sentence.locator(".voice-words")).last();
      await expect(spoken).toHaveCSS("font-family", serif);
      await expect(title).not.toHaveCSS("font-family", serif);
      const detail = await select(
        await openDrawer(page, a),
        a,
        "Nordwind pilot",
      );
      const main = detail.getByRole("link", {
        name: (a.words ?? englishWords).call("Mira"),
      });
      expect(Math.round((await main.boundingBox())?.height ?? 0)).toBe(
        mainHeight,
      );
      await shoot(page, info, "W23", desktop);
    },
  },
];
