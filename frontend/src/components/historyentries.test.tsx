/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { type Locale, LocaleProvider, translate } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { RecordHistory } from "./historyentries";

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function render(ui: ReactNode, locale: Locale = "en") {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const repriced = {
  id: "h1",
  actor_type: "human",
  actor_id: "human:u1",
  actor_name: "Demo Admin",
  action: "update",
  occurred_at: "2026-07-14T10:00:00Z",
  summary: "Demo Admin updated the record",
  before: { amount_minor: 2500000 },
  after: { amount_minor: 4150000 },
};

function servingOnePage(entries: readonly unknown[]) {
  return vi.fn(async () =>
    jsonResponse({ data: entries, page: { next_cursor: null } }),
  );
}

describe("RecordHistory field detail", () => {
  // The detail used to live behind a sub-tab nobody lands on. What a change
  // DID is the reason a reader opens this list at all.
  it("shows what one entry changed, on the list the reader lands on", async () => {
    vi.stubGlobal("fetch", servingOnePage([repriced]));
    render(<RecordHistory kind="deal" id="d1" currency="EUR" />);
    expect(await screen.findByText("Value")).toBeTruthy();
    expect(screen.getByText(/25,000/)).toBeTruthy();
    expect(screen.getByText(/41,500/)).toBeTruthy();
    expect(screen.queryByText("2500000")).toBeNull();
  });

  it("says nothing extra for an entry that carries no images", async () => {
    vi.stubGlobal(
      "fetch",
      servingOnePage([{ ...repriced, before: null, after: null }]),
    );
    render(<RecordHistory kind="deal" id="d1" currency="EUR" />);
    expect(
      await screen.findByText("Demo Admin updated the record"),
    ).toBeTruthy();
    expect(screen.queryByText("Value")).toBeNull();
  });
});

// A change one field wide, restorable, with a version to pin the write.
const restorable = {
  ...repriced,
  undoable: { undoable: true, reason: null, detail: null },
};
const twoFields = {
  ...restorable,
  before: { amount_minor: 2500000, name: "Globex" },
  after: { amount_minor: 4150000, name: "Globex Renewal" },
};
const RESTORE = { version: 7, onRestored: () => {} };

function restoreCalls(fetchMock: ReturnType<typeof vi.fn>) {
  return fetchMock.mock.calls
    .map(([input]) => (input instanceof Request ? input : null))
    .filter((request) => request !== null)
    .filter((request) => request.url.includes("/restore"));
}

describe("putting one change back", () => {
  it("sends the restore pinned to the version it was read at", async () => {
    const fetchMock = servingOnePage([restorable]);
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));

    await waitFor(() => expect(restoreCalls(fetchMock)).toHaveLength(1));
    const [request] = restoreCalls(fetchMock);
    expect(request.method).toBe("POST");
    expect(request.url).toContain("/records/deal/d1/history/h1/restore");
    expect(request.headers.get("If-Match")).toBe("7");
  });

  // A restore that answers 200 and says nothing of what stayed archived reads
  // as a whole record. The answer announces it, and the restore's own line
  // keeps saying so once the refetch pairs it with the pressed entry.
  it("says what an archive's restore could not bring back", async () => {
    const archived = {
      ...restorable,
      action: "archive",
      before: null,
      after: { archived_at: "2026-07-14T10:00:00Z" },
    };
    const reversal = {
      ...repriced,
      id: "h2",
      action: "restore",
      undid_audit_log_id: "h1",
      occurred_at: "2026-07-14T11:00:00Z",
      left_behind: [{ kind: "relationship" }, { kind: "tag" }],
    };
    let restored = false;
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("/restore")) {
        restored = true;
        return jsonResponse(reversal);
      }
      return jsonResponse({
        data: restored ? [reversal, archived] : [archived],
        page: { next_cursor: null },
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: /^undo$/i,
      }),
    );

    const said = /2 items could not/i;
    const visible = () =>
      screen
        .queryAllByText(said)
        .filter((line) => line.closest(".sr-only") === null);
    await waitFor(() => expect(visible()).toHaveLength(1));
    expect(visible()[0]?.closest("li")).toBeTruthy();
    expect(screen.getByRole("status").textContent).toMatch(said);

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["history.reversal.expand"],
      }),
    );
    expect(visible()).toHaveLength(1);
  });

  it.each(["lead", "contact", "company", "deal"] as const)(
    "keeps what stayed off on a %s's restore entry, with no press",
    async (kind) => {
      vi.stubGlobal(
        "fetch",
        servingOnePage([
          { ...repriced, action: "restore", left_behind: [{ kind: "tag" }] },
          { ...repriced, id: "h0", action: "archive" },
        ]),
      );
      render(<RecordHistory kind={kind} id="r1" />);

      const [restoredEntry, archivedEntry] =
        await screen.findAllByRole("listitem");
      expect(within(restoredEntry).getByText(/1 item could not/i)).toBeTruthy();
      expect(within(archivedEntry).queryByText(/could not come/i)).toBeNull();
      expect(screen.queryByRole("status")).toBeNull();
    },
  );

  // The count belongs to the record it was produced for: a panel that stays
  // mounted while the reader moves to another record must not carry it over.
  it("does not show one record's left-behind notice on the next record", async () => {
    const archived = {
      ...restorable,
      action: "archive",
      before: null,
      after: { archived_at: "2026-07-14T10:00:00Z" },
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input instanceof Request ? input.url : input);
        if (url.includes("/restore")) {
          return jsonResponse({ ...repriced, left_behind: [{ kind: "tag" }] });
        }
        return jsonResponse({ data: [archived], page: { next_cursor: null } });
      }),
    );
    const user = userEvent.setup();
    const view = render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );
    await user.click(await screen.findByRole("button", { name: /^undo$/i }));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: /^undo$/i,
      }),
    );
    expect(await screen.findByText(/1 item could not/i)).toBeTruthy();

    view.rerender(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <RecordHistory kind="deal" id="d2" currency="EUR" restore={RESTORE} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    await screen.findByRole("button", { name: /^undo$/i });
    expect(screen.queryByText(/could not come back/i)).toBeNull();
  });

  // A greyed control that says nothing is the shape this feature exists to
  // remove: the reason is the information.
  it("states the reason a refused change cannot be put back", async () => {
    vi.stubGlobal(
      "fetch",
      servingOnePage([
        {
          ...repriced,
          undoable: {
            undoable: false,
            reason: "superseded",
            detail: "amount_minor",
          },
        },
      ]),
    );
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    const button = await screen.findByRole("button", { name: /^undo$/i });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(/fields have changed since/i)).toBeTruthy();
  });

  // The same words on both sides of the press. A refusal discovered at press
  // time and one shown up front must not read as two different products.
  it("answers a refused press in the words the refused button uses", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("/restore")) {
        return jsonResponse(
          { type: "about:blank", status: 409, code: "already_undone" },
          409,
        );
      }
      return jsonResponse({
        data: [restorable],
        page: { next_cursor: null },
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));

    expect(await screen.findByText(/was already undone/i)).toBeTruthy();
  });

  // The record moved, not the change. The reader is told so and the history is
  // re-read, rather than being handed a failure they cannot act on.
  it("says the record moved and re-reads it on a version skew", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.includes("/restore")) {
        return jsonResponse(
          { type: "about:blank", status: 409, code: "version_skew" },
          409,
        );
      }
      return jsonResponse({
        data: [restorable],
        page: { next_cursor: null },
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    const reread = vi.fn();
    const user = userEvent.setup();
    render(
      <RecordHistory
        kind="deal"
        id="d1"
        currency="EUR"
        restore={{ version: 7, onRestored: reread }}
      />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));

    expect(await screen.findByText(/record changed while open/i)).toBeTruthy();
    expect(reread).toHaveBeenCalled();
  });

  // A write on somebody else's data, touching more than one field, is worth a
  // sentence naming what moves before it lands.
  it("names the fields before putting more than one of them back", async () => {
    const fetchMock = servingOnePage([twoFields]);
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(
        "2 fields revert to their values before this change:",
      ),
    ).toBeTruthy();
    expect(within(dialog).getByText("Value")).toBeTruthy();
    expect(within(dialog).getByText("Name")).toBeTruthy();
    expect(restoreCalls(fetchMock)).toHaveLength(0);

    await user.click(within(dialog).getByRole("button", { name: /^undo$/i }));
    await waitFor(() => expect(restoreCalls(fetchMock)).toHaveLength(1));
  });

  // Undoing a create archives the whole record, which no field list describes:
  // the dialog says what happens before the press lands.
  it("says an undo of a create archives the record, before it lands", async () => {
    const created = {
      ...restorable,
      action: "create",
      summary: "The mailbox created the record",
      before: null,
      after: null,
    };
    const fetchMock = servingOnePage([created]);
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(englishCopy["history.undo.confirmCreateBody"]),
    ).toBeTruthy();
    expect(restoreCalls(fetchMock)).toHaveLength(0);
    await user.click(within(dialog).getByRole("button", { name: /^undo$/i }));
    await waitFor(() => expect(restoreCalls(fetchMock)).toHaveLength(1));
  });

  it("confirms an undo of an archive without the plural field sentence", async () => {
    const archived = {
      ...restorable,
      action: "archive",
      summary: "Someone archived the record",
      before: null,
      after: null,
    };
    const fetchMock = servingOnePage([archived]);
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(
      <RecordHistory kind="deal" id="d1" currency="EUR" restore={RESTORE} />,
    );

    await user.click(await screen.findByRole("button", { name: /^undo$/i }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByText(/revert/i)).toBeNull();
    expect(dialog.querySelector(".form-stack")).toBeNull();
    expect(restoreCalls(fetchMock)).toHaveLength(0);
    await user.click(within(dialog).getByRole("button", { name: /^undo$/i }));
    await waitFor(() => expect(restoreCalls(fetchMock)).toHaveLength(1));
  });

  // Nothing to pin the write against is nothing to offer: a restore with no
  // precondition is last-write-wins, which this control may not choose.
  it("offers no verb on a record read back without a version", async () => {
    vi.stubGlobal("fetch", servingOnePage([restorable]));
    render(
      <RecordHistory
        kind="deal"
        id="d1"
        currency="EUR"
        restore={{ version: undefined, onRestored: () => {} }}
      />,
    );

    expect(await screen.findByText("Value")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^undo$/i })).toBeNull();
  });
});

describe("a change made through an agent client", () => {
  const viaClient = {
    id: "h3",
    actor_type: "agent",
    actor_id: "agent:p1",
    passport_id: "0199a000-0000-7000-8000-000000000001",
    on_behalf_of_name: "Ada Authority",
    agent_client: "Claude",
    action: "archive",
    occurred_at: "2026-07-15T10:00:00Z",
    summary: "Ada Authority, via Claude, archived the record",
  };

  it.each([
    ["en", 1],
    ["de", 0],
    ["vi", 0],
  ] as const)(
    "names the contact and the client in %s, and draws the server's sentence only where it is the same",
    async (locale, serverSentences) => {
      vi.stubGlobal("fetch", servingOnePage([viaClient]));
      render(<RecordHistory kind="deal" id="d1" currency="EUR" />, locale);
      const subject = translate(locale, "history.subject.viaClient", {
        name: viaClient.on_behalf_of_name,
        client: viaClient.agent_client,
      });
      expect(
        await screen.findByText(
          translate(locale, "history.verb.archive", { subject }),
        ),
      ).toBeTruthy();
      expect(screen.queryAllByText(viaClient.summary)).toHaveLength(
        serverSentences,
      );
    },
  );
});
