// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import {
  CAPTURE_CONTACT_PARAM,
  captureReviewTarget,
} from "../../lib/capturereview";
import { routeHash } from "../../lib/router";
import { hashWithParams } from "../../lib/urlstate";
import {
  heldThreadList,
  heldThreadPresentation,
} from "../../testing/heldthreads.fixtures";
import { linkedInReachFixture } from "../../testing/reachfixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { ConnectionOutcomesCard } from "./connection-outcomes";

// What a mailbox is holding back from the team. The states worth a picture are
// the two a reader must tell apart at a glance: a thread a classifier JUDGED,
// and one it has not answered about at all — which during an outage is every
// row on the page.

type HeldThread = components["schemas"]["HeldThread"];
type HeldThreadList = components["schemas"]["HeldThreadListResponse"];

const HELD_LEGAL: HeldThread = {
  thread_key: "t-2",
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
  kind: "legal",
  subject: "Entwurf Aufhebungsvertrag",
  activity_id: "01a05500-0000-7000-8000-0000000000a2",
  occurred_at: "2026-08-29T15:40:00Z",
  // More outside addresses than the row names: the rest are counted.
  participants: [
    {
      address: "k.huber@kanzlei-huber-partner.example",
      contact_id: "0190b7a2-0000-7000-8000-0000000000c7",
    },
    { address: "office@kanzlei-huber-partner.example" },
    { address: "a.lindqvist@betriebsrat.example" },
    { address: "hr-legal@steireif.de" },
    { address: "assistenz@kanzlei-huber-partner.example" },
  ],
  participant_count: 8,
};

const MIXED: HeldThread[] = [
  // Pending leads, which is the ordering the endpoint guarantees and the whole
  // reason this page is worth opening during an outage.
  // Each readable row carries its activity_id beside its subject. The two come
  // through the same content clause on the server, so a fixture with one and
  // not the other draws the withheld reading over a subject it was given.
  {
    thread_key: "t-1",
    status: "pending",
    pending: true,
    attempts: 4,
    has_message: true,
    subject: "Angebot Q4 — Rückfragen",
    activity_id: "01a05500-0000-7000-8000-0000000000a1",
    occurred_at: "2026-08-30T09:12:00Z",
    participants: [
      {
        address: "m.ortiz@steireif.de",
        contact_id: "0190b7a2-0000-7000-8000-000000000012",
      },
    ],
    participant_count: 1,
  },
  HELD_LEGAL,
  {
    thread_key: "t-3",
    status: "unsure",
    pending: false,
    attempts: 2,
    has_message: true,
    subject: "Re: Termin",
    activity_id: "01a05500-0000-7000-8000-0000000000a3",
    occurred_at: "2026-08-28T11:02:00Z",
    // Only colleagues were on it, so the row names nobody.
    participants: [],
    participant_count: 0,
  },
  // A message held by this seat that this seat may not READ: somebody else's
  // personnel mail, on a thread they are holding. It exists — so it is not the
  // erased row below — and neither its subject nor its id crossed the content
  // clause, so it names itself and offers nothing.
  {
    thread_key: "t-5",
    status: "held",
    pending: false,
    attempts: 1,
    has_message: true,
    kind: "personnel",
    // A message known only by its date shows that date and no time.
    occurred_at: "2026-08-28T12:00:00Z",
    occurred_precision: "day",
  },
  // The verdict outlives its evidence: an erasure inside the window nulls the
  // activity and the hold stands. The row says the message is gone rather than
  // drawing a blank cell that reads as a message with no subject.
  {
    thread_key: "t-4",
    status: "held",
    pending: false,
    attempts: 1,
    // No message left: the release is refused with a reason rather than
    // offering a control whose only outcome is an error.
    has_message: false,
    kind: "personal",
  },
];

const FURTHER: HeldThread = {
  thread_key: "t-5",
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
  subject: "On a further page",
  activity_id: "01a05500-0000-7000-8000-0000000000f1",
  kind: "personal",
};

// The mail behind a row, as the review reads it.
function story(
  rows: HeldThread[],
  over: Partial<HeldThreadList> = {},
  further: HeldThread[] = [],
  routes: RouteMap = {},
) {
  return () => {
    let asked = 0;
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /capture/held-threads": () => {
        asked += 1;
        return jsonResponse(
          asked > 1 && further.length > 0
            ? heldThreadList(further)
            : heldThreadList(rows, over),
        );
      },
      "GET /capture/senders": () => jsonResponse({ data: [] }),
      "GET /capture/contacts-awaiting-decision": () =>
        jsonResponse({ data: [] }),
      "GET /me/linkedin-reach": () => jsonResponse(linkedInReachFixture()),
      ...Object.fromEntries(
        rows
          .filter((row) => row.activity_id)
          .map((row) => [
            `GET /activities/${row.activity_id}/email-presentation`,
            () => jsonResponse(heldThreadPresentation(row)),
          ]),
      ),
      ...routes,
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <ConnectionOutcomesCard />
          <ToastRegion />
        </ToastProvider>
      </StoryProviders>
    );
  };
}

// The list opens from its row, in a drawer portalled to the body.
async function openHeld(canvasElement: HTMLElement) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: "View Mail not shared with the team",
    }),
  );
  const drawer = await within(canvasElement.ownerDocument.body).findByRole(
    "dialog",
    { name: englishCopy["heldThreads.title"] },
  );
  await userEvent.click(
    within(drawer).getByRole("button", {
      name: englishCopy["heldThreads.browse"],
    }),
  );
  return drawer;
}

const meta = {
  title: "Settings/You/Connections/Held threads",
  component: ConnectionOutcomesCard,
} satisfies Meta<typeof ConnectionOutcomesCard>;
export default meta;

type Story = StoryObj<typeof meta>;

// The drawer is narrower than the fold width, so who a thread is with sits
// on its own line under line one.
export const Mixed: Story = {
  render: story(MIXED),
  play: async ({ canvasElement }) => {
    // state: the drawer is portalled and exists only once the card's row is pressed
    const drawer = await openHeld(canvasElement);
    await within(drawer).findByRole("button", {
      name: "Entwurf Aufhebungsvertrag",
    });
  },
};

// Two rows ticked: the bar counts them and offers both answers for the lot.
export const TickedRows: Story = {
  render: story(MIXED),
  play: async ({ canvasElement }) => {
    // state: the bar's verbs show only once rows are ticked
    const drawer = await openHeld(canvasElement);
    await userEvent.click(
      await within(drawer).findByRole("checkbox", {
        name: "Select Angebot Q4 — Rückfragen",
      }),
    );
    await userEvent.click(
      within(drawer).getByRole("checkbox", {
        name: "Select Entwurf Aufhebungsvertrag",
      }),
    );
    await within(drawer).findByText("2 selected");
  },
};

// Escape takes the ticks away and leaves the drawer open on its list.
export const TicksClearedByEscape: Story = {
  render: story(MIXED),
  play: async ({ canvasElement }) => {
    // browser: keys, Escape clears the ticks before it closes the drawer
    const drawer = await openHeld(canvasElement);
    const box = await within(drawer).findByRole("checkbox", {
      name: "Select Angebot Q4 — Rückfragen",
    });
    await userEvent.click(box);
    await within(drawer).findByText("1 selected");
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(box).not.toBeChecked());
    await expect(drawer).toBeVisible();
    await expect(drawer.closest("[inert]")).toBeNull();
  },
};

// One thread at a time: the mail, what comes next, and the three answers.
export const ReviewOneByOne: Story = {
  render: story(MIXED),
  play: async ({ canvasElement }) => {
    // state: the review opens only from its button inside the drawer
    const drawer = await openHeld(canvasElement);
    await userEvent.click(
      within(drawer).getByRole("button", {
        name: englishCopy["heldThreads.review"],
      }),
    );
    await within(drawer).findByRole("heading", {
      name: "Angebot Q4 — Rückfragen",
    });
  },
};

// A mailbox holding more than a page: the counts are the whole list's, and
// the rest arrives behind "Show more".
export const ALongList: Story = {
  render: story(
    MIXED,
    {
      page: { next_cursor: "page-2", has_more: true },
      counts: {
        pending: 212,
        unsure: 18,
        held: 940,
        held_by_owner: 3,
        stalled: 1,
      },
    },
    [FURTHER],
  ),
  play: async ({ canvasElement }) => {
    // state: the further page arrives only once Load more is pressed
    const drawer = await openHeld(canvasElement);
    await userEvent.click(
      await within(drawer).findByRole("button", { name: "Load more" }),
    );
    await within(drawer).findByText("On a further page");
    await waitFor(async () => {
      await expect(
        within(drawer).queryByRole("button", { name: "Load more" }),
      ).toBeNull();
    });
  },
};

const SHARED_TWO = ["t-1", "t-2"];

// Shares two threads, then answers their Undo with `undone`.
function undoAnswers(undone: () => Response) {
  return () => {
    let asked = 0;
    return story(MIXED, {}, [], {
      "POST /activities/threads/audience": () => {
        asked += 1;
        return asked === 1 ? batchAnswer(true, SHARED_TWO) : undone();
      },
    })();
  };
}

function batchAnswer(
  shared: boolean,
  reached: string[],
  unfinished: string[] = [],
) {
  return jsonResponse({
    decided: reached.map((thread_key) => ({
      thread_key,
      outcome: { messages: 1, shared, held_by_others: 0, activity_ids: [] },
    })),
    skipped: [],
    unfinished,
  });
}

async function shareTwoThenUndo(canvasElement: HTMLElement) {
  const drawer = await openHeld(canvasElement);
  for (const subject of [
    "Angebot Q4 — Rückfragen",
    "Entwurf Aufhebungsvertrag",
  ]) {
    await userEvent.click(
      await within(drawer).findByRole("checkbox", {
        name: `Select ${subject}`,
      }),
    );
  }
  const bar = (await within(drawer).findByText("2 selected")).parentElement;
  if (!bar) throw new Error("the ticked rows have no bar");
  await userEvent.click(
    within(bar).getByRole("button", { name: englishCopy["heldThreads.share"] }),
  );
  const page = within(canvasElement.ownerDocument.body);
  await userEvent.click(
    await page.findByRole("button", { name: englishCopy["common.undo"] }),
  );
  await page.findByRole("button", { name: englishCopy["common.retry"] });
}

// A failed Undo leaves the threads shared, so its message stays with a Retry.
export const UndoFailed: Story = {
  render: undoAnswers(() =>
    jsonResponse({ title: "Unavailable", status: 503 }, 503),
  ),
  play: async ({ canvasElement }) => {
    // state: the message follows only a press on the share's Undo
    await shareTwoThenUndo(canvasElement);
  },
};

export const UndoFailedDark: Story = {
  ...UndoFailed,
  globals: { theme: "dark" },
};

// The server kept one thread private again and stopped before the other.
export const UndoStoppedPartWay: Story = {
  render: undoAnswers(() => batchAnswer(false, ["t-1"], ["t-2"])),
  play: async ({ canvasElement }) => {
    // state: the message follows only a press on the share's Undo
    await shareTwoThenUndo(canvasElement);
  },
};

// Nothing held is a READING, not an absent list: the row says so, with no
// list to open.
export const NothingHeld: Story = {
  render: story([]),
};

// Every row pending, which is what a classifier outage looks like from the
// owner's side — and the state the attempts count exists for.
export const Outage: Story = {
  render: story(
    MIXED.map((row, i) => ({
      ...row,
      status: "pending",
      pending: true,
      kind: undefined,
      attempts: i + 1,
    })),
  ),
  play: async ({ canvasElement }) => {
    // state: the drawer is portalled and exists only once the card's row is pressed
    await openHeld(canvasElement);
  },
};

// A long subject truncates inside its column. A kind this build has no word
// for still reads as words, and a thread with no message left says so.
const EDGES: HeldThread[] = [
  {
    ...HELD_LEGAL,
    thread_key: "t-long",
    subject:
      "Quarterly procurement review: revised framework agreement, annex C pricing schedule and the open questions from legal about indemnity caps",
  },
  { ...HELD_LEGAL, thread_key: "t-new-kind", kind: "export_control" },
  {
    ...HELD_LEGAL,
    thread_key: "t-erased",
    has_message: false,
    subject: undefined,
    activity_id: undefined,
    occurred_at: undefined,
    participants: undefined,
    participant_count: undefined,
  },
];

export const Edges: Story = {
  render: story([...MIXED, ...EDGES]),
  play: async ({ canvasElement }) => {
    // state: the drawer is portalled and exists only once the card's row is pressed
    await openHeld(canvasElement);
  },
};

// Folded, the same addresses are a caption line of their own under line one.
export const MixedPhone: Story = {
  render: story([...MIXED, ...EDGES]),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, the participants column folds away to no height on a phone
    const drawer = await openHeld(canvasElement);
    await within(drawer).findAllByRole("button", {
      name: "Entwurf Aufhebungsvertrag",
    });
    const beside = drawer.querySelector(".held-threads-parties");
    await expect(beside?.getBoundingClientRect().height).toBe(0);
  },
};

export const SearchFirst: Story = {
  render: story(MIXED),
  play: async ({ canvasElement }) => {
    // state: the drawer is portalled and exists only once the card's row is pressed
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "View Mail not shared with the team",
      }),
    );
    const dialog = await within(canvasElement.ownerDocument.body).findByRole(
      "dialog",
      { name: englishCopy["heldThreads.title"] },
    );
    await waitFor(() =>
      expect(within(dialog).getByRole("searchbox")).toBeVisible(),
    );
    await within(dialog).findByRole("button", {
      name: englishCopy["heldThreads.browse"],
    });
  },
};

// A contact's timeline links here with the contact in the address, so the
// drawer opens on that contact's threads and says whose they are.
const CONTACT_ID = "0190b7a2-0000-7000-8000-0000000000c7";

// Only the read narrowed to the contact answers `filtered`; the card's own
// unfiltered read answers the whole list, as it does in the product.
function fromContact(filtered: () => Response) {
  const target = captureReviewTarget("held", CONTACT_ID);
  const hash = hashWithParams(routeHash(target.route), target.params);
  return {
    beforeEach: () => {
      const prior = globalThis.location.hash;
      globalThis.location.hash = hash;
      return () => {
        globalThis.location.hash = prior;
      };
    },
    render: () => {
      installFetchStub({
        "GET /me": meRoute({}),
        "GET /capture/held-threads": () => jsonResponse(heldThreadList(MIXED)),
        [`GET /contacts/${CONTACT_ID}`]: () =>
          jsonResponse({ id: CONTACT_ID, full_name: "Katharina Huber" }),
        "GET /capture/senders": () => jsonResponse({ data: [] }),
        "GET /capture/contacts-awaiting-decision": () =>
          jsonResponse({ data: [] }),
        "GET /me/linkedin-reach": () => jsonResponse(linkedInReachFixture()),
      });
      const routed = globalThis.fetch;
      globalThis.fetch = ((input: RequestInfo | URL, init?: RequestInit) => {
        const url = new URL(
          input instanceof Request ? input.url : String(input),
          globalThis.location.href,
        );
        return url.pathname.endsWith("/capture/held-threads") &&
          url.searchParams.has(CAPTURE_CONTACT_PARAM)
          ? Promise.resolve(filtered())
          : routed(input, init);
      }) as typeof fetch;
      globalThis.location.hash = hash;
      return (
        <StoryProviders>
          <ConnectionOutcomesCard />
        </StoryProviders>
      );
    },
  };
}

export const FromContact: Story = {
  ...fromContact(() => jsonResponse(heldThreadList([HELD_LEGAL]))),
  play: async ({ canvasElement }) => {
    // state: the contact's threads arrive once its narrowed read answers
    const drawer = await within(canvasElement.ownerDocument.body).findByRole(
      "dialog",
      { name: englishCopy["heldThreads.title"] },
    );
    await within(drawer).findByRole("button", {
      name: "Entwurf Aufhebungsvertrag",
    });
    await waitFor(() =>
      expect(
        within(drawer).getByRole("button", {
          name: englishCopy["heldThreads.allThreads"],
        }),
      ).toBeVisible(),
    );
  },
};

// An archived contact, or one the reader may not read, is refused, which is
// not the same as a contact with nothing held.
export const FromRefusedContact: Story = {
  ...fromContact(() =>
    jsonResponse({ status: 404, code: "not_found", title: "Not found" }, 404),
  ),
  play: async ({ canvasElement }) => {
    // state: the refusal arrives once the contact's narrowed read answers
    const drawer = await within(canvasElement.ownerDocument.body).findByRole(
      "dialog",
      { name: englishCopy["heldThreads.title"] },
    );
    await expect(await within(drawer).findByRole("alert")).toHaveTextContent(
      englishCopy["heldThreads.contactNotLoaded"],
    );
  },
};
