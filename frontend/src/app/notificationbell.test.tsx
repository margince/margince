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
import {
  type Locale,
  LocaleProvider,
  translate,
  translatePlural,
} from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { meFixture } from "../testing/mefixture";
import { NotificationBell } from "./notificationbell";
import { overflowingNotices } from "./notifications.storykit";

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
    kind: "lead_sla",
    subject,
    created_at: "2026-09-15T09:00:00Z",
    counted: extra.read_at === undefined,
    ...extra,
  };
}

// backendFor answers the centre with the given notices and settles them the way
// the server does — the per-notice read and the bulk read both stamp `read_at`,
// and `unread_count` is recomputed from what is left, which is what the badge
// clearing depends on.
//
// The bulk settle's own answer is only for the toast (notificationundo.test.tsx);
// the badge re-asks instead of trusting a number that left the server earlier.
function backendFor(notices: readonly Notice[]) {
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
        const marked = state.filter((row) => row.counted).length;
        state = state.map((row) => ({
          ...row,
          read_at: row.read_at ?? "2026-09-15T10:00:00Z",
          counted: false,
        }));
        return jsonResponse({ id: "press-1", marked_read_count: marked });
      }
      const settled = /\/notices\/([^/]+)\/read$/.exec(req.url);
      if (settled) {
        calls.push(`read ${settled[1]}`);
        state = state.map((row) =>
          row.id === settled[1]
            ? { ...row, read_at: "2026-09-15T10:00:00Z", counted: false }
            : row,
        );
        return new Response(null, { status: 204 });
      }
      if (req.url.includes("/notices")) {
        return jsonResponse({
          items: state,
          unread_count: state.filter((row) => row.counted).length,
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
        return problem("the notice store is unavailable");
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

function problem(detail: string) {
  return jsonResponse(
    {
      type: "about:blank",
      title: "Internal Server Error",
      status: 500,
      code: "internal",
      detail,
    },
    500,
  );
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

const LEAD = "11111111-1111-4111-8111-111111111111";
const APPROVAL = "22222222-2222-4222-8222-222222222222";

async function openCentre(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(`^${englishCopy["notifications.bell"]}`),
    }),
  );
  return screen.findByRole("heading", {
    level: 2,
    name: englishCopy["notifications.centre"],
  });
}

const rowOf = (subject: string) =>
  screen.getByText(subject).closest("li") as HTMLElement;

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
    vi.stubGlobal("fetch", backendFor(overflowingNotices).fetchMock);
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /134 waiting/i });
    expect(within(bell).getByText("99+")).not.toBeNull();
  });

  // A badge reading "0" is a mark the eye stops on to learn there is nothing.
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

    const bell = await screen.findByRole("button", {
      name: englishCopy["notifications.bell"],
    });
    await waitFor(() =>
      expect(bell.getAttribute("aria-expanded")).toBe("false"),
    );
    expect(within(bell).queryByText("0")).toBeNull();
  });

  // The marks a reader sees add up to the badge. An unread notice of a muted
  // class draws quiet and still can be settled.
  it("draws an unread notice of a muted class quiet, outside the count", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A coach left you a nudge", {
          kind: "coach_nudge",
          counted: false,
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await screen.findByText("A coach left you a nudge");

    const row = rowOf("A coach left you a nudge");
    expect(
      within(row).queryByText(englishCopy["notifications.unread"]),
    ).toBeNull();
    expect(row.querySelector(".notifrow-dot")).toBeNull();
    expect(
      within(row).getByRole("button", {
        name: englishCopy["notifications.markRead"],
      }),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: /waiting/i })).toBeNull();
  });

  it("lands a reader on the centre's heading, one step from the bell", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([notice("n1", "A lead is past its deadline")]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    const bell = await screen.findByRole("button", { name: /waiting/i });
    const heading = await openCentre(user);
    await waitFor(() => expect(document.activeElement).toBe(heading));

    await user.tab({ shift: true });
    expect(document.activeElement).toBe(bell);
  });

  it("lists the newest notice first, under the day it came", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-09-15T12:00:00Z"));
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          created_at: "2026-09-15T10:00:00Z",
        }),
        notice("n2", "An automation could not run", {
          created_at: "2026-09-14T10:00:00Z",
        }),
        notice("n3", "A mailbox stopped answering", {
          created_at: "2026-09-08T10:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    try {
      await openCentre(user);

      const days = await screen.findAllByRole("heading", { level: 3 });
      expect(days.map((day) => day.textContent)).toEqual([
        "Today",
        "Yesterday",
        "Earlier",
      ]);
      const items = screen.getAllByRole("listitem");
      expect(
        items.map(
          (item) => item.querySelector(".notifrow-subject")?.textContent,
        ),
      ).toEqual([
        "A lead is past its deadline",
        "An automation could not run",
        "A mailbox stopped answering",
      ]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("says when each notice was raised, and the whole moment on hover", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-09-15T12:00:00Z"));
    vi.stubGlobal(
      "fetch",
      backendFor([notice("n1", "A lead is past its deadline")]).fetchMock,
    );
    try {
      const user = userEvent.setup();
      render(<NotificationBell />);

      await openCentre(user);
      await screen.findByText("A lead is past its deadline");

      const when = rowOf("A lead is past its deadline").querySelector("time");
      expect(when?.getAttribute("datetime")).toBe("2026-09-15T09:00:00Z");
      expect(when?.getAttribute("title")).toBe(
        formatDateTime("2026-09-15T09:00:00Z", "en", browserZone()),
      );
      expect(when?.textContent).toBe("3 hours ago");
      expect(
        within(rowOf("A lead is past its deadline")).getByText(
          englishCopy["notifications.kind.leadDeadline"],
        ),
      ).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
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

    await openCentre(user);

    const row = await screen.findByRole("listitem");
    expect(within(row).getByText("Update a deal")).toBeTruthy();
    // The values come from the parts, so a comma inside one stays inside it.
    expect(within(row).getByText(/Smith, Jones & Co$/)).toBeTruthy();
    expect(within(row).queryByText(/amount_minor=/)).toBeNull();
  });

  it("closes again on Escape", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([notice("n1", "A lead is past its deadline")]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    expect(
      await screen.findByText("A lead is past its deadline"),
    ).not.toBeNull();

    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByText("A lead is past its deadline")).toBeNull(),
    );
  });

  it("starts on what is unread and ends it with the way into the rest", async () => {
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

    await openCentre(user);

    expect(
      screen
        .getByRole("button", {
          name: new RegExp(`^${englishCopy["notifications.unread"]}`),
        })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(await screen.findByText("A lead is past its deadline")).toBeTruthy();
    expect(screen.queryByText("An automation could not run")).toBeNull();
    expect(
      screen.queryByText(englishCopy["notifications.upToDate"]),
    ).toBeNull();

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["notifications.showOlderCount_one"].replace(
          "{count}",
          "1",
        ),
      }),
    );

    expect(
      screen
        .getByRole("button", { name: englishCopy["notifications.filter.all"] })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    const items = await screen.findAllByRole("listitem");
    expect(
      within(items[0] as HTMLElement).getByText(
        englishCopy["notifications.unread"],
      ),
    ).toBeTruthy();
    expect(
      within(items[1] as HTMLElement).queryByText(
        englishCopy["notifications.unread"],
      ),
    ).toBeNull();
  });

  it("starts on all of it when nothing is unread", async () => {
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

    await openCentre(user);

    expect(
      await screen.findByText("An automation could not run"),
    ).not.toBeNull();
    expect(
      screen
        .getByRole("button", { name: englishCopy["notifications.filter.all"] })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(
      screen.getByRole("button", { name: englishCopy["notifications.unread"] }),
    ).toBeTruthy();
    // With nothing unread, a bulk settle would write over an empty set.
    expect(
      screen.queryByRole("button", {
        name: englishCopy["notifications.markAllRead"],
      }),
    ).toBeNull();
  });

  it("settles everything waiting, and the count goes with it", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline"),
      notice("n2", "An automation could not run"),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    // The rows draw from a lazy chunk, and the reader settles what they saw.
    await screen.findByText("A lead is past its deadline");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["notifications.markAllRead"],
      }),
    );

    await waitFor(() => expect(backend.calls()).toEqual(["read-all"]));
    // The badge clears from the server's re-answer: the bulk settle covers
    // notices the centre never shows, so the screen keeps no number of its own.
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /waiting/i })).toBeNull(),
    );
    for (const item of screen.getAllByRole("listitem")) {
      expect(
        within(item).queryByText(englishCopy["notifications.unread"]),
      ).toBeNull();
    }
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });

  it("settles one notice on its own and keeps it in view", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline"),
      notice("n2", "An automation could not run"),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await screen.findByText("A lead is past its deadline");
    await user.click(
      within(rowOf("A lead is past its deadline")).getByRole("button", {
        name: englishCopy["notifications.markRead"],
      }),
    );

    // The id on the wire is the row's, not the first unread one.
    await waitFor(() => expect(backend.calls()).toEqual(["read n1"]));
    await waitFor(() =>
      expect(
        within(rowOf("A lead is past its deadline")).queryByText(
          englishCopy["notifications.unread"],
        ),
      ).toBeNull(),
    );
  });

  it("stays on Unread when the reader settles the last unread notice", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline"),
      notice("n2", "An automation could not run", {
        read_at: "2026-09-14T10:00:00Z",
      }),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await screen.findByText("A lead is past its deadline");
    await user.click(
      within(rowOf("A lead is past its deadline")).getByRole("button", {
        name: englishCopy["notifications.markRead"],
      }),
    );

    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /waiting/i })).toBeNull(),
    );
    expect(
      screen
        .getByRole("button", { name: englishCopy["notifications.unread"] })
        .getAttribute("aria-pressed"),
    ).toBe("true");
    expect(screen.getByText("A lead is past its deadline")).toBeTruthy();
    expect(screen.queryByText("An automation could not run")).toBeNull();
  });

  it("names the notice a Mark read acts on", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([notice("n1", "A lead is past its deadline")]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await screen.findByText("A lead is past its deadline");

    expect(
      within(rowOf("A lead is past its deadline")).getByRole("button", {
        name: englishCopy["notifications.markRead"],
        description: "A lead is past its deadline",
      }),
    ).toBeTruthy();
  });

  it("makes the whole notice one link to its record, named by its headline", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "A lead is past its deadline", {
          target: { type: "lead", id: LEAD },
        }),
        notice("n2", "Is boris@customer.example a contact worth keeping?", {
          kind: "approval_pending",
          target: { type: "approval", id: APPROVAL },
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);

    const lead = await screen.findByRole("link", {
      name: "A lead is past its deadline",
      description: englishCopy["notifications.action.openLead"],
    });
    expect(lead.getAttribute("href")).toBe(`/#/leads/${LEAD}`);
    const approval = screen.getByRole("link", {
      name: "Is boris@customer.example a contact worth keeping?",
      description: englishCopy["notifications.action.review"],
    });
    expect(approval.getAttribute("href")).toBe(`/#/home?approval=${APPROVAL}`);
    for (const row of screen.getAllByRole("listitem")) {
      expect(within(row).getAllByRole("link")).toHaveLength(1);
    }
  });

  it("settles a notice the reader opens, and leaves for its record", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline", {
        target: { type: "lead", id: LEAD },
      }),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await user.click(
      await screen.findByRole("link", { name: "A lead is past its deadline" }),
    );

    await waitFor(() => expect(backend.calls()).toEqual(["read n1"]));
    await waitFor(() =>
      expect(
        screen.queryByRole("link", { name: /past its deadline/i }),
      ).toBeNull(),
    );
  });

  it("leaves a notice opened in a new tab unread", async () => {
    const backend = backendFor([
      notice("n1", "A lead is past its deadline", {
        target: { type: "lead", id: LEAD },
      }),
    ]);
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    const link = await screen.findByRole("link", {
      name: "A lead is past its deadline",
    });
    // A browser leaves this tab alone; happy-dom would follow the link here.
    document.addEventListener("click", (event) => event.preventDefault(), {
      once: true,
    });
    await user.keyboard("{Control>}");
    await user.click(link);
    await user.keyboard("{/Control}");

    expect(backend.calls()).toEqual([]);
    expect(
      within(rowOf("A lead is past its deadline")).getByText(
        englishCopy["notifications.unread"],
      ),
    ).toBeTruthy();
  });

  // Violet is a claim about provenance: drawn for the notice an agent
  // authored and for no other row.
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

    await openCentre(user);

    const items = await screen.findAllByRole("listitem");
    expect(
      within(items[0] as HTMLElement).getByText(
        englishCopy["trust.agentUnnamed"],
      ),
    ).not.toBeNull();
    expect(
      within(items[1] as HTMLElement).queryByText(
        englishCopy["trust.agentUnnamed"],
      ),
    ).toBeNull();
  });

  it("marks a notice that reports a failure, and no other", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        notice("n1", "Background correction stopped", {
          kind: "data_task_failed",
        }),
        notice("n2", "A lead is past its deadline", {
          created_at: "2026-09-14T09:00:00Z",
        }),
      ]).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await screen.findByText("Background correction stopped");

    expect(
      within(rowOf("Background correction stopped")).getByText(
        englishCopy["notifications.failed"],
      ),
    ).toBeTruthy();
    expect(
      within(rowOf("A lead is past its deadline")).queryByText(
        englishCopy["notifications.failed"],
      ),
    ).toBeNull();
  });

  // A refused settle otherwise looks like a click that did nothing.
  it("says why when the bulk settle is refused", async () => {
    vi.stubGlobal("fetch", refusingBackend("read-all").fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["notifications.markAllRead"],
      }),
    );

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("the notice store is unavailable");
    expect(
      screen.getByRole("button", { name: /waiting/i }).textContent,
    ).toContain("2");
  });

  it("says under the notice itself when it will not settle", async () => {
    vi.stubGlobal("fetch", refusingBackend("one").fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await screen.findByText("A lead is past its deadline");
    await user.click(
      within(rowOf("A lead is past its deadline")).getByRole("button", {
        name: englishCopy["notifications.markRead"],
      }),
    );

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(
      englishCopy["notifications.markReadFailed"],
    );
    expect(alert.textContent).toContain("the notice store is unavailable");
    expect(rowOf("A lead is past its deadline").contains(alert)).toBe(true);
    expect(
      within(rowOf("A lead is past its deadline")).getByText(
        englishCopy["notifications.unread"],
      ),
    ).toBeTruthy();
  });

  // The centre unmounts on dismissal, so a refusal kept there would be gone
  // when the reader came back to a count that had not moved.
  it("still says why after the reader closes the centre and returns", async () => {
    vi.stubGlobal("fetch", refusingBackend("read-all").fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["notifications.markAllRead"],
      }),
    );
    expect((await screen.findByRole("alert")).textContent).toContain(
      "the notice store is unavailable",
    );

    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    await openCentre(user);

    expect((await screen.findByRole("alert")).textContent).toContain(
      "the notice store is unavailable",
    );
  });

  it("says so when nothing has been raised at all, and where to choose what comes", async () => {
    vi.stubGlobal("fetch", backendFor([]).fetchMock);
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);

    expect(
      await screen.findByText(englishCopy["notifications.empty"]),
    ).not.toBeNull();
    const settings = screen.getAllByRole("link", {
      name: englishCopy["notifications.settings"],
    });
    for (const link of settings) {
      expect(link.getAttribute("href")).toBe("/#/settings/notifications");
    }
    expect(settings).toHaveLength(2);
  });

  it("says the centre did not load, with a retry and no server wording", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.endsWith("/v1/me")) return jsonResponse(meFixture({}));
        return problem("the notice store is unavailable");
      }),
    );
    const user = userEvent.setup();
    render(<NotificationBell />);

    await openCentre(user);

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(
      englishCopy["notifications.loadFailed"],
    );
    expect(alert.textContent).not.toContain(englishCopy["common.error"]);
    expect(alert.textContent).not.toContain("Internal Server Error");
    expect(
      screen.getByRole("button", { name: englishCopy["common.retry"] }),
    ).toBeTruthy();
  });

  // Two notices: German agrees a verb with its count, and one notice is the
  // one case that cannot see a wrong plural.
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

    await user.click(
      await screen.findByRole("button", {
        name: translatePlural("de", "notifications.bellWaiting", 2, {
          count: "2",
        }),
      }),
    );

    expect(
      await screen.findByRole("button", {
        name: translate("de", "notifications.markAllRead"),
      }),
    ).not.toBeNull();
  });
});
