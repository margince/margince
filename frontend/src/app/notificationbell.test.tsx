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
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { formatDateTime } from "../format/format";
import { browserZone } from "../format/timezone";
import { type Locale, LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import { NotificationBell } from "./notificationbell";

// The chrome's notification centre: the count a reader sees without opening
// anything, and the panel behind it.
//
// No grant fixture appears below on purpose — the store is principal-scoped, so
// a reader only ever sees their own notices and there is no seat that could be
// refused the panel.

type Notice = components["schemas"]["NotificationItem"];

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function notice(
  id: string,
  subject: string,
  extra: Partial<Notice> = {},
): Notice {
  return {
    id,
    kind: "automation_failed",
    subject,
    created_at: "2026-09-15T09:00:00Z",
    ...extra,
  };
}

// backendFor answers the centre with the given notices and settles them the way
// the server does — the per-notice read and the bulk read both stamp `read_at`,
// and `unread_count` is recomputed from what is left, which is what the badge
// clearing depends on.
//
// The bulk settle answers 204 with NO BODY on purpose: the server's own count
// also covers notices the centre never shows, so no number reaches the UI and
// the screen re-asks instead.
function backendFor(notices: Notice[]) {
  let state = notices;
  const calls: string[] = [];
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({}));
      }
      if (req.url.includes("/notices/read-all")) {
        calls.push("read-all");
        state = state.map((row) => ({
          ...row,
          read_at: row.read_at ?? "2026-09-15T10:00:00Z",
        }));
        return new Response(null, { status: 204 });
      }
      const settled = /\/notices\/([^/]+)\/read$/.exec(req.url);
      if (settled) {
        calls.push(`read ${settled[1]}`);
        state = state.map((row) =>
          row.id === settled[1]
            ? { ...row, read_at: "2026-09-15T10:00:00Z" }
            : row,
        );
        return new Response(null, { status: 204 });
      }
      if (req.url.includes("/notices")) {
        return jsonResponse({
          items: state,
          unread_count: state.filter((row) => !row.read_at).length,
        });
      }
      throw new Error(`unexpected request: ${req.method} ${req.url}`);
    },
  );
  return { fetchMock, calls: () => calls };
}

// A backend that answers the centre normally and REFUSES one of the two settle
// verbs. `which` names the verb so each arm is tested for itself: the two write
// through different mutations, and a surface that reported one and swallowed
// the other would pass a test that only pressed the loud one.
function refusingBackend(which: "read-all" | "one") {
  const refused = which === "read-all" ? "/notices/read-all" : "/read";
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({}));
      }
      if (req.method === "POST" && req.url.includes(refused)) {
        return jsonResponse(
          {
            type: "about:blank",
            title: "Internal Server Error",
            status: 500,
            code: "internal",
            detail: "the notice store is unavailable",
          },
          500,
        );
      }
      return jsonResponse({
        items: [
          notice("n1", "A lead is past its deadline"),
          notice("n2", "An automation could not run", {
            created_at: "2026-09-14T09:00:00Z",
          }),
        ],
        unread_count: 2,
      });
    },
  );
  return { fetchMock };
}

const render = (ui: ReactNode, locale: Locale = "en") => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("NotificationBell", () => {
  it("carries how many notices are waiting", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "An automation could not run"),
        notice("n2", "A lead is past its deadline"),
      ]).fetchMock,
    );
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /2 waiting/i });
    expect(within(bell).getByText("2")).not.toBeNull();
  });

  it("stops a three-digit count at 99+ and keeps the whole figure in its name", async () => {
    const waiting = Array.from({ length: 134 }, (_, index) =>
      notice(`n${index}`, "A lead is past its deadline"),
    );
    vi.stubGlobal("fetch", backendFor(waiting).fetchMock);
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /134 waiting/i });
    expect(within(bell).getByText("99+")).not.toBeNull();
  });

  // A ZERO IS NOT A COUNT WORTH DRAWING. A badge reading "0" is a mark the eye
  // stops on to learn there is nothing, which is the one thing an unmarked bell
  // already says.
  it("draws no count when nothing is waiting", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "An automation could not run", {
          read_at: "2026-09-15T09:30:00Z",
        }),
      ]).fetchMock,
    );
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /notifications/i });
    await waitFor(() =>
      expect(bell.getAttribute("aria-expanded")).toBe("false"),
    );
    expect(within(bell).queryByText("0")).toBeNull();
  });

  it("opens the centre on the bell and lists the newest notice first", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline"),
        notice("n2", "An automation could not run", {
          created_at: "2026-09-14T09:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const items = await screen.findAllByRole("listitem");
    expect(items[0]?.textContent).toContain("A lead is past its deadline");
    expect(items[1]?.textContent).toContain("An automation could not run");
  });

  it("heads an approval notice with its sentence and lists the values from its parts", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice(
          "n1",
          "Update a deal: amount_minor=100, name=Smith, Jones & Co",
          {
            kind: "approval_pending",
            summary_parts: {
              sentence: "Update a deal",
              fields: [
                { field: "amount_minor", value: "100" },
                { field: "name", value: "Smith, Jones & Co" },
              ],
              more_fields: 0,
            },
          },
        ),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const row = await screen.findByRole("listitem");
    expect(within(row).getByText("Update a deal")).toBeTruthy();
    // The values come from the parts, so a comma inside one stays inside it.
    expect(within(row).getByText(/Smith, Jones & Co$/)).toBeTruthy();
    expect(within(row).queryByText(/amount_minor=/)).toBeNull();
    expect(
      within(row).queryByText(
        englishCopy["notifications.class.approval_pending.label"],
      ),
    ).toBeNull();
  });

  it("says when each notice was raised", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          created_at: "2026-09-15T09:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const [row] = await screen.findAllByRole("listitem");
    const when = row.querySelector("time");
    expect(when?.getAttribute("datetime")).toBe("2026-09-15T09:00:00Z");
    expect(when?.textContent).toBe(
      formatDateTime("2026-09-15T09:00:00Z", "en", browserZone()),
    );
  });

  // The chrome's one dismissal, so the centre closes the way every other
  // popover in the strip does.
  it("closes again on Escape", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([notice("n1", "A lead is past its deadline")]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));
    expect(
      await screen.findByText("A lead is past its deadline"),
    ).not.toBeNull();

    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByText("A lead is past its deadline")).toBeNull(),
    );
  });

  // A notice already answered still belongs in the centre — it is history — and
  // has to read as answered rather than as one more thing waiting.
  it("tells a settled notice from one still waiting", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline"),
        notice("n2", "An automation could not run", {
          created_at: "2026-09-14T09:00:00Z",
          read_at: "2026-09-14T10:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const items = await screen.findAllByRole("listitem");
    expect(within(items[0] as HTMLElement).getByText("Unread")).not.toBeNull();
    expect(within(items[1] as HTMLElement).queryByText("Unread")).toBeNull();
  });

  it("settles what the reader could see, and the count goes with it", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline"),
      notice("n2", "An automation could not run"),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));
    await user.click(
      await screen.findByRole("button", { name: /mark all read/i }),
    );

    await waitFor(() => expect(backend.calls()).toEqual(["read-all"]));
    // The badge clears from the server's own re-answer rather than from a
    // number this screen kept: the bulk settle covers notices the centre never
    // shows, so its count is not one the UI may quote.
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /waiting/i })).toBeNull(),
    );
  });

  it("settles one notice on its own", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline"),
      notice("n2", "An automation could not run"),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));
    const items = await screen.findAllByRole("listitem");
    await user.click(
      within(items[0] as HTMLElement).getByRole("button", {
        name: /mark read/i,
      }),
    );

    // The id on the wire is the row's, not the first unread one the handler
    // could have found for itself.
    await waitFor(() => expect(backend.calls()).toEqual(["read n1"]));
    await waitFor(() =>
      expect(
        within(screen.getAllByRole("listitem")[0] as HTMLElement).queryByText(
          "Unread",
        ),
      ).toBeNull(),
    );
  });

  it("links a notice about a record to that record", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const link = await screen.findByRole("link", {
      name: "A lead is past its deadline",
    });
    expect(link.getAttribute("href")).toBe(
      "/#/leads/11111111-1111-4111-8111-111111111111",
    );
  });

  it("links a notice asking for a decision to that decision", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "Is boris@customer.example a contact worth keeping?", {
          kind: "approval_pending",
          target: {
            type: "approval",
            id: "22222222-2222-4222-8222-222222222222",
          },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const link = await screen.findByRole("link", {
      name: "Is boris@customer.example a contact worth keeping?",
    });
    expect(link.getAttribute("href")).toBe(
      "/#/home?approval=22222222-2222-4222-8222-222222222222",
    );
  });

  it("offers each notice the move its target names, beside Mark read", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
        }),
        notice("n2", "Is boris@customer.example a contact worth keeping?", {
          kind: "approval_pending",
          target: {
            type: "approval",
            id: "22222222-2222-4222-8222-222222222222",
          },
        }),
        notice("n3", "Background correction stopped: Folding domains", {
          kind: "data_task_failed",
          target: {
            type: "data_task",
            id: "33333333-3333-4333-8333-333333333333",
          },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const rows = await screen.findAllByRole("listitem");
    const verb = (row: number, name: string) =>
      within(rows[row] as HTMLElement).getByRole("link", { name });
    expect(verb(0, "Open lead").getAttribute("href")).toBe(
      "/#/leads/11111111-1111-4111-8111-111111111111",
    );
    expect(
      verb(1, englishCopy["notifications.action.review"]).getAttribute("href"),
    ).toBe("/#/home?approval=22222222-2222-4222-8222-222222222222");
    expect(
      verb(2, englishCopy["notifications.action.systemHealth"]).getAttribute(
        "href",
      ),
    ).toBe("/#/settings/system-health/diagnostics?section=dataTasks.title");
    for (const row of rows) {
      expect(
        within(row).getByRole("button", { name: "Mark read" }),
      ).not.toBeNull();
    }
  });

  it("keeps a read notice's move and drops only its Mark read", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          read_at: "2026-09-15T10:00:00Z",
          target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(
      await screen.findByRole("button", { name: /notifications/i }),
    );

    expect(
      (await screen.findByRole("link", { name: "Open lead" })).getAttribute(
        "href",
      ),
    ).toBe("/#/leads/11111111-1111-4111-8111-111111111111");
    expect(screen.queryByRole("button", { name: "Mark read" })).toBeNull();
  });

  // A record KIND this app has no page for is named and not linked. Offering a
  // link into nothing is worse than offering none.
  it("names a notice it cannot route to, without linking it", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A mailbox stopped answering", {
          target: { type: "activity", id: "a1" },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    expect(
      await screen.findByText("A mailbox stopped answering"),
    ).not.toBeNull();
    expect(screen.queryByRole("link")).toBeNull();
  });

  // INDIGO IS A CLAIM ABOUT PROVENANCE, so it is drawn for the one notice an
  // agent authored and for no other row.
  it("says which notice an agent authored, and marks no other", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A draft is ready for you", {
          origin: {
            event_id: "22222222-2222-4222-8222-222222222222",
            actor_type: "agent",
            actor_id: "agent:drafter",
            occurred_at: "2026-09-15T08:59:00Z",
          },
        }),
        notice("n2", "An automation could not run", {
          created_at: "2026-09-14T09:00:00Z",
          origin: {
            event_id: "33333333-3333-4333-8333-333333333333",
            actor_type: "system",
            actor_id: "system:automations",
            occurred_at: "2026-09-14T08:59:00Z",
          },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));

    const items = await screen.findAllByRole("listitem");
    expect(
      within(items[0] as HTMLElement).getByText("By an agent"),
    ).not.toBeNull();
    expect(
      within(items[1] as HTMLElement).queryByText("By an agent"),
    ).toBeNull();
  });

  // A REFUSED SETTLE LEAVES THE SAME RENDERING AS A CLICK THAT DID NOTHING:
  // the mark stops turning and the badge does not move. Without a word on
  // screen the reader cannot tell a failure from a miss, and has no reason to
  // try again.
  it("says why when the bulk settle is refused", async () => {
    vi.stubGlobal("fetch", refusingBackend("read-all").fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));
    await user.click(
      await screen.findByRole("button", { name: /mark all read/i }),
    );

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("the notice store is unavailable");
    // And the count does not pretend the settle landed.
    expect(
      screen.getByRole("button", { name: /waiting/i }).textContent,
    ).toContain("2");
  });

  it("says why when one notice will not settle", async () => {
    vi.stubGlobal("fetch", refusingBackend("one").fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));
    const items = await screen.findAllByRole("listitem");
    await user.click(
      within(items[0] as HTMLElement).getByRole("button", {
        name: /mark read/i,
      }),
    );

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("the notice store is unavailable");
    // The row stays unsettled, so the verb is still there to press again.
    expect(
      within(screen.getAllByRole("listitem")[0] as HTMLElement).getByText(
        "Unread",
      ),
    ).not.toBeNull();
  });

  it("says so when nothing has been raised at all", async () => {
    vi.stubGlobal("fetch", backendFor([]).fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(
      await screen.findByRole("button", { name: /notifications/i }),
    );

    expect(
      await screen.findByText(englishCopy["notifications.empty"]),
    ).not.toBeNull();
  });

  // A PANEL IS CHROME OVER THE PAGE IT OPENS. The popover deliberately ignores
  // clicks inside itself (app/popover.ts), so a destination that should also
  // close has to say so — otherwise the centre stands over the record it just
  // sent the reader to.
  it("leaves when a notice sends the reader to its record", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          target: { type: "lead", id: "11111111-1111-4111-8111-111111111111" },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(await screen.findByRole("button", { name: /waiting/i }));
    await user.click(
      await screen.findByRole("link", { name: "A lead is past its deadline" }),
    );

    await waitFor(() =>
      expect(
        screen.queryByRole("link", { name: /past its deadline/i }),
      ).toBeNull(),
    );
  });

  // The panel is drawn at the body, so Tab reaches it by nothing but the rule
  // in design-system/portalfocus.ts: a keyboard reader who presses the bell
  // lands inside, and stepping back off the first stop returns to the bell.
  it("takes a keyboard reader into the panel and back to the bell", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline"),
        notice("n2", "An automation could not run", {
          created_at: "2026-09-14T09:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /waiting/i });
    await user.click(bell);

    const settleAll = await screen.findByRole("button", {
      name: /mark all read/i,
    });
    await waitFor(() => expect(document.activeElement).toBe(settleAll));

    await user.tab({ shift: true });
    expect(document.activeElement).toBe(bell);
  });

  // A REFUSAL OUTLIVES THE PANEL IT WAS RAISED IN. The centre is unmounted by
  // the dismissal, so a settle whose failure lived there would be gone by the
  // time the reader came back to a count that had not moved.
  it("still says why after the reader closes the centre and returns", async () => {
    vi.stubGlobal("fetch", refusingBackend("read-all").fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /waiting/i });
    await user.click(bell);
    await user.click(
      await screen.findByRole("button", { name: /mark all read/i }),
    );
    expect((await screen.findByRole("alert")).textContent).toContain(
      "the notice store is unavailable",
    );

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    await user.click(bell);

    expect((await screen.findByRole("alert")).textContent).toContain(
      "the notice store is unavailable",
    );
  });

  // The bulk verb is an offer to settle something, so it is absent when there
  // is nothing: an enabled button whose whole effect is a write over an empty
  // set tells a reader there is work here that they cannot see.
  it("offers no bulk settle when nothing is waiting", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "An automation could not run", {
          read_at: "2026-09-15T09:30:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await user.click(
      await screen.findByRole("button", { name: /notifications/i }),
    );

    expect(
      await screen.findByText("An automation could not run"),
    ).not.toBeNull();
    expect(screen.queryByRole("button", { name: /mark all read/i })).toBeNull();
  });

  // TWO notices, not one. German agrees a verb with its count, so a bell name
  // built on "wartet" reads correctly at one and wrongly at every other number
  // — and a single-notice fixture is exactly the one case that cannot see it.
  it("reads the centre in the reader's own language, at a plural count", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline"),
        notice("n2", "An automation could not run", {
          created_at: "2026-09-14T09:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />, "de");

    const bell = await screen.findByRole("button", {
      name: "Benachrichtigungen, 2 offen",
    });
    await user.click(bell);

    expect(
      await screen.findByRole("button", {
        name: /Alle als gelesen markieren/i,
      }),
    ).not.toBeNull();
  });
});
