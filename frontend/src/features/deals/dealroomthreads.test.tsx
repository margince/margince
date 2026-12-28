/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ProblemError } from "../../lib/problem";
import {
  type BoardDocument,
  type DealRoomThread,
  DocumentBoard,
  type ThreadVerbs,
} from "./dealroomthreads";

// The board is drawn once for BOTH sides of a Deal Room, and the buyer's half
// is served to somebody outside the company entirely. What a refused
// write says here is therefore read by a party with no seat, no role and no
// business knowing the shape of the authority model that refused them.

afterEach(cleanup);

const DOCUMENT: BoardDocument = {
  id: "doc-1",
  groupKey: "contract",
  title: "Rahmenvertrag",
  filename: "rahmenvertrag.pdf",
  meta: "rahmenvertrag.pdf",
};

function thread(over: Partial<DealRoomThread> = {}): DealRoomThread {
  return {
    id: "th-1",
    document_id: "doc-1",
    state: "open",
    required_change: false,
    comments: [
      {
        id: "c-1",
        body: "Which clause covers the notice period?",
        author: { name: "Buyer", side: "buyer" },
        created_at: "2026-08-01T09:00:00Z",
      },
    ],
    created_at: "2026-08-01T09:00:00Z",
    updated_at: "2026-08-01T09:00:00Z",
    visible_to_buyer: true,
    ...over,
  } as DealRoomThread;
}

function draw(verbs: Partial<ThreadVerbs> = {}, threads = [thread()]) {
  render(
    <LocaleProvider initial="en">
      <DocumentBoard
        title="Documents"
        groups={[{ key: "contract", label: "Contract" }]}
        documents={[DOCUMENT]}
        threads={threads}
        empty="No documents yet"
        verbs={{ mayRequireChange: false, ...verbs }}
      />
    </LocaleProvider>,
  );
}

describe("what a tile says about its document", () => {
  // "Unanswered" is the buyer's last word standing: open, and nobody on the
  // seller's side has replied since. A thread the seller answered and a thread
  // resolved are both settled, and a settled question counted as waiting would
  // send a rep chasing nothing.
  it("counts the questions the seller has not answered, and only those", () => {
    draw({}, [
      thread({ id: "waiting" }),
      thread({
        id: "answered",
        comments: [
          {
            id: "a-1",
            body: "Where is the notice period?",
            author: { name: "Buyer", side: "buyer" },
            created_at: "2026-08-01T09:00:00Z",
          },
          {
            id: "a-2",
            body: "Clause 12.",
            author: { name: "Seller", side: "seller" },
            created_at: "2026-08-01T10:00:00Z",
          },
        ],
      } as Partial<DealRoomThread>),
      thread({ id: "settled", state: "resolved" }),
    ]);
    const tile = screen.getByRole("article", { name: "Rahmenvertrag" });
    expect(within(tile).getByText("1 unanswered")).toBeInTheDocument();
  });

  it("makes no waiting claim when every question is answered", () => {
    draw({}, [thread({ state: "resolved" })]);
    expect(screen.queryByText(/unanswered/)).toBeNull();
  });

  // Reading in place is a verb only the side that can draw the file has; a
  // tile handed no `read` draws no button rather than one that does nothing.
  it("offers to read the document only when this side can draw it", async () => {
    const read = vi.fn();
    render(
      <LocaleProvider initial="en">
        <DocumentBoard
          title="Documents"
          groups={[{ key: "contract", label: "Contract" }]}
          documents={[{ ...DOCUMENT, read }]}
          threads={[]}
          empty="No documents yet"
          verbs={{ mayRequireChange: false }}
        />
      </LocaleProvider>,
    );
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: "Read Rahmenvertrag" }),
    );
    expect(read).toHaveBeenCalledOnce();
    // The title is the tile's own door: pressing the paper opens it too.
    await user.click(screen.getByRole("button", { name: "Rahmenvertrag" }));
    expect(read).toHaveBeenCalledTimes(2);
    cleanup();
    draw();
    expect(screen.queryByRole("button", { name: /^Read/ })).toBeNull();
    expect(screen.queryByRole("button", { name: "Rahmenvertrag" })).toBeNull();
  });

  // The stamp and the size are read off what the caller knows, never fetched:
  // a tile is a fact about a file, and it must be drawable before the bytes are.
  it("stamps the kind and the size from the filename and the recorded size", () => {
    render(
      <LocaleProvider initial="en">
        <DocumentBoard
          title="Documents"
          groups={[{ key: "contract", label: "Contract" }]}
          documents={[{ ...DOCUMENT, byteSize: 412_000 }]}
          threads={[]}
          empty="No documents yet"
          verbs={{ mayRequireChange: false }}
        />
      </LocaleProvider>,
    );
    const tile = screen.getByRole("article", { name: "Rahmenvertrag" });
    expect(tile.querySelector(".board-doc-kind")?.textContent).toBe("PDF");
    expect(tile.querySelector(".board-doc-meta")?.textContent).toBe(
      "rahmenvertrag.pdf · 412 kB",
    );
  });
});

describe("a comment", () => {
  // Who said it, which side they are, and when — on one line, because a
  // buyer reading a thread three weeks later has all three questions.
  it("carries its author, their side and the time it was written", () => {
    draw();
    const line = screen.getByText("Buyer").closest(".thread-author");
    expect(line?.textContent).toMatch(/^Buyer · buyer · .*2026/);
    expect(line?.closest("li")?.querySelector(".avatar")).not.toBeNull();
  });
});

describe("a refused reply", () => {
  // The server's own sentence, composed for a reader, reaches them untouched —
  // the opposite path from the permission refusal below, where the catalog
  // REPLACES a detail that was never composed for a reader.
  it("keeps the reader's draft and passes the server's own sentence through", async () => {
    const user = userEvent.setup();
    const reply = vi.fn(async () => {
      throw new ProblemError({
        code: "deal_room_thread_resolved",
        detail:
          "deal room is resolved: this thread is resolved; open a new one to continue",
      });
    });
    draw({ reply });

    await user.type(screen.getByLabelText(/reply/i), "Clause 7.");
    await user.click(screen.getByRole("button", { name: /^Reply$/ }));

    // The server's OWN sentence, composed for a reader, still reaches them.
    await waitFor(() =>
      expect(screen.getByText(/open a new one to continue/)).toBeTruthy(),
    );
    // And the draft survives — a refused write must not also lose the words.
    expect(screen.getByLabelText(/reply/i)).toHaveValue("Clause 7.");
  });

  // The disclosure. `auth.Require` builds a refusal's detail from the RBAC
  // object and the verb, and this board renders to a buyer who is not in the
  // company at all.
  it("never hands a refused party the RBAC object and verb", async () => {
    const user = userEvent.setup();
    const reply = vi.fn(async () => {
      throw new ProblemError({
        code: "permission_denied",
        detail: "dealroom.reply: permission denied",
      });
    });
    draw({ reply });

    await user.type(screen.getByLabelText(/reply/i), "Clause 7.");
    await user.click(screen.getByRole("button", { name: /^Reply$/ }));

    await waitFor(() =>
      expect(screen.getByText(/do not have permission/)).toBeTruthy(),
    );
    expect(screen.queryByText(/dealroom\.reply/)).toBeNull();
  });

  it("reports a failure nobody phrased for a reader as the shared line", async () => {
    const user = userEvent.setup();
    // A rejected fetch: wording nobody wrote for a user, and often our own
    // internals. It reads as the shared failure line rather than reaching the
    // screen as-is.
    const reply = vi.fn(async () => {
      throw new TypeError("Failed to fetch");
    });
    draw({ reply });

    await user.type(screen.getByLabelText(/reply/i), "Clause 7.");
    await user.click(screen.getByRole("button", { name: /^Reply$/ }));

    await waitFor(() =>
      expect(screen.getByText(englishCopy["common.errorNoCause"])).toBeTruthy(),
    );
    expect(screen.queryByText(/Failed to fetch/)).toBeNull();
  });
});

describe("a refused new thread", () => {
  it("answers a permission refusal in the reader's words", async () => {
    const user = userEvent.setup();
    const open = vi.fn(async () => {
      throw new ProblemError({
        code: "permission_denied",
        detail: "dealroom.open_thread: permission denied",
      });
    });
    draw({ open });

    await user.click(
      screen.getByRole("button", { name: englishCopy["threads.askAbout"] }),
    );
    // Scoped to THIS composer: the room-wide one below carries the same verb,
    // and a bare getByRole would be ambiguous rather than wrong.
    const field = screen.getByLabelText(englishCopy["threads.askAbout"]);
    await user.type(field, "Is clause 7 negotiable?");
    const composer = field.closest(".thread-composer");
    if (composer === null) {
      throw new Error("the document composer did not render");
    }
    await user.click(
      within(composer as HTMLElement).getByRole("button", { name: "Post" }),
    );

    await waitFor(() =>
      expect(screen.getByText(/do not have permission/)).toBeTruthy(),
    );
    expect(screen.queryByText(/dealroom\.open_thread/)).toBeNull();
  });
});

// A reader who may NOT write — a seller previewing the room, a read-only
// seat, a closed room. What they see has to answer two questions at once:
// that writing is refused, and WHERE writing would otherwise happen. Drawing
// nothing answers only the first, and a rep previewing their own room then
// cannot tell a commenting buyer's page from a read-only one, because the two
// render identically.
describe("a board nobody may write to", () => {
  const REFUSAL = "A preview cannot write.";

  it("still shows where a reply would go, refused and reasoned", () => {
    draw({ refusal: REFUSAL });

    const ask = screen.getByRole("button", {
      name: englishCopy["threads.askAbout"],
    });
    // Refused, not absent: the affordance is on the page and cannot be used.
    expect(ask).toHaveAttribute("aria-disabled", "true");
    // And the reason reaches a screen reader from the control itself, rather
    // than living only in prose somewhere below it.
    const describedBy = ask.getAttribute("aria-describedby");
    expect(describedBy).toBeTruthy();
    const reason = document.getElementById(describedBy as string);
    expect(reason?.textContent).toContain(REFUSAL);
  });

  // A room with no documents has no card to carry the affordance, and this is
  // the case a rep previewing a NEW room lands on first. Before, they saw a
  // sentence and nothing else, which is indistinguishable from a room where
  // nobody may ever write.
  it("shows the affordance in a room that has no documents yet", () => {
    render(
      <LocaleProvider initial="en">
        <DocumentBoard
          title="Documents"
          groups={[]}
          documents={[]}
          threads={[]}
          empty="No documents yet"
          verbs={{ mayRequireChange: false, refusal: REFUSAL }}
        />
      </LocaleProvider>,
    );
    const start = screen.getByRole("button", { name: "New thread" });
    expect(start).toHaveAttribute("aria-disabled", "true");
    const reason = document.getElementById(
      start.getAttribute("aria-describedby") as string,
    );
    expect(reason?.textContent).toContain(REFUSAL);
  });

  it("says the reason once, not under every document", () => {
    // TWO documents: the count is what distinguishes "stated once and pointed
    // at" from "repeated under each file", and with one document both spell
    // the same number.
    render(
      <LocaleProvider initial="en">
        <DocumentBoard
          title="Documents"
          groups={[{ key: "contract", label: "Contract" }]}
          documents={[DOCUMENT, { ...DOCUMENT, id: "doc-2", title: "Anhang" }]}
          threads={[]}
          empty="No documents yet"
          verbs={{ mayRequireChange: false, refusal: REFUSAL }}
        />
      </LocaleProvider>,
    );
    // Both cards carry a refused control...
    expect(
      screen.getAllByRole("button", { name: englishCopy["threads.askAbout"] }),
    ).toHaveLength(2);
    // ...and every one of them points at the SAME single sentence.
    expect(screen.getAllByText(REFUSAL)).toHaveLength(1);
    const ids = screen
      .getAllByRole("button", { name: englishCopy["threads.askAbout"] })
      .map((b) => b.getAttribute("aria-describedby"));
    expect(new Set(ids).size).toBe(1);
  });

  it("offers no composer at all when there is no reason to give", () => {
    // No `refusal` and no `open`: nothing to say and nothing to press, so the
    // board must not grow a dead control with an empty explanation. The room
    // composer is the one that would, since it draws a button unconditionally
    // once a refusal exists.
    draw({});
    expect(
      screen.queryByRole("button", { name: englishCopy["threads.askAbout"] }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "New thread" })).toBeNull();
  });
});

describe("the deck layout", () => {
  function deck(threads: DealRoomThread[]) {
    render(
      <LocaleProvider initial="en">
        <DocumentBoard
          title="Documents"
          groups={[{ key: "contract", label: "Contract" }]}
          documents={[DOCUMENT]}
          threads={threads}
          empty="No documents yet"
          verbs={{ mayRequireChange: false }}
          layout="deck"
        />
      </LocaleProvider>,
    );
  }

  it("names the document each thread in the conversation is about", () => {
    deck([
      thread(),
      thread({ id: "th-2", document_id: "doc-gone" }),
      thread({ id: "th-3", document_id: null }),
    ]);

    expect(screen.getByText("About Rahmenvertrag")).toBeInTheDocument();
    expect(
      screen.getByText(englishCopy["threads.aboutRemoved"]),
    ).toBeInTheDocument();
    expect(screen.getAllByText(/^About /)).toHaveLength(2);
  });
});

describe("a document the buyer no longer gets", () => {
  // The buyer's list drops the threads about such a file, so a reply there
  // would reach nobody; the question stays readable.
  it.each(["stacked", "deck"] as const)(
    "takes no reply on its existing threads (%s)",
    (layout) => {
      render(
        <LocaleProvider initial="en">
          <DocumentBoard
            title="Documents"
            groups={[{ key: "contract", label: "Contract" }]}
            documents={[{ ...DOCUMENT, lapsed: true }]}
            threads={[thread()]}
            empty="No documents yet"
            layout={layout}
            verbs={{
              mayRequireChange: false,
              reply: vi.fn(async () => undefined),
              resolve: vi.fn(async () => undefined),
              open: vi.fn(async () => undefined),
            }}
          />
        </LocaleProvider>,
      );
      expect(
        screen.getByText("Which clause covers the notice period?"),
      ).toBeInTheDocument();
      expect(screen.queryByRole("button", { name: "Reply" })).toBeNull();
      expect(screen.queryByRole("textbox", { name: "Reply" })).toBeNull();
    },
  );
});

describe("a conversation the buyer can no longer see", () => {
  it("is marked for the seller, and a visible one is not", () => {
    draw({}, [
      thread({ id: "th-gone", visible_to_buyer: false }),
      thread({ id: "th-kept", visible_to_buyer: true }),
    ]);
    expect(
      screen.getAllByText(englishCopy["threads.hiddenFromBuyer"]),
    ).toHaveLength(1);
  });
});

describe("the room panel's count", () => {
  it.each([
    ["en", "1,204"],
    ["de", "1.204"],
  ] as const)("is written in the reader's notation (%s)", (locale, count) => {
    const roomThreads = Array.from({ length: 1204 }, (_, index) =>
      thread({
        id: `thread-${index}`,
        document_id: null,
        state: "resolved",
        comments: [],
      }),
    );
    render(
      <LocaleProvider initial={locale}>
        <DocumentBoard
          title="Documents"
          groups={[{ key: "contract", label: "Contract" }]}
          documents={[DOCUMENT]}
          threads={roomThreads}
          empty="No documents yet"
          verbs={{ mayRequireChange: false }}
        />
      </LocaleProvider>,
    );

    const room = screen.getByRole("region", {
      name: translate(locale, "threads.roomTitle"),
    });
    expect(
      within(room).getByText(count).closest(".panel-head .badge"),
    ).not.toBeNull();
  });
});
