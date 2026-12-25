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
import { ConnectedAgentsCard } from "../../features/automations/connected-agents";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { SettingsScreen, settingsAddress } from "./settings";

// The split GET /passports feeds: a passport the human minted belongs to the
// passports card, a connection's credential to this one. `connection` decides,
// which is what the label fixtures below exist to prove — a minted passport
// NAMED like a connection stays a passport, and a real connection is shown
// under its client's registered name rather than the oauth: label it carries.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  // The clock is pinned for the WHOLE file, because these fixtures carry
  // absolute expiry dates and the card's state is derived by comparing them to
  // now. Left on the real clock, every row here reads as live until the day
  // CONNECTION.expires_at arrives and lapsed from then on — so the suite passed
  // for a month and then began failing by the calendar, naming code nobody had
  // touched. Two cases already stubbed their own time; pinning it here is the
  // invariant rather than three more copies of the same guard.
  vi.setSystemTime(new Date("2026-08-03T09:00:00Z"));
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  globalThis.localStorage.clear();
});

// The zone the viewer's browser reports, as `browserZone()` asks for it.
// Restored by the afterEach above, so a case pretending to sit elsewhere never
// decides what the next one renders.
function pretendViewerZone(timeZone: string): void {
  const real = Intl.DateTimeFormat().resolvedOptions();
  vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
    ...real,
    timeZone,
  });
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// A DCR client id is opaque, high-entropy and machine-issued — which is the
// whole reason it must not be what a human sees. Spelled once, obviously
// synthetic, and NOT copied from a real installation: a plausible-looking one
// reads as a credential to every secret scanner that meets it, and it would be
// someone's actual identifier sitting in a fixture.
const DCR_CLIENT_ID = "dcr-client-id-0000000000000000000000000000";

const MINTED = {
  id: "pp-minted",
  // Deliberately spelled like a connection's stored label: the card must split
  // on the `connection` field, never on this prefix.
  label: "oauth:not-a-connection",
  scopes: ["read", "draft"],
  created_at: "2026-07-01T08:00:00Z",
  expires_at: "2026-08-01T08:00:00Z",
  revoked_at: null,
  connection: null,
};

const CONNECTED = {
  id: "pp-connection",
  label: `oauth:${DCR_CLIENT_ID}`,
  scopes: ["read", "draft", "write"],
  created_at: "2026-07-20T08:00:00Z",
  // Far future on purpose: LIVE is a comparison against now, and the tests
  // that render this fixture do not pin the clock — an expiry near the
  // authoring date turns into a time bomb the morning it passes (it did).
  expires_at: "2036-08-20T08:00:00Z",
  revoked_at: null,
  connection: {
    client_id: DCR_CLIENT_ID,
    client_name: "Claude Code",
    connected_at: "2026-07-02T09:00:00Z",
    renewable: false,
  },
};

// The same connection after its credential simply ran out. Its grant carries no
// offline_access (renewable: false), so it cannot mint a replacement — this is
// how a connection ends WITHOUT anything writing revoked_at, the state that
// used to render as live.
const LAPSED = {
  ...CONNECTED,
  id: "pp-lapsed",
  expires_at: "2026-07-30T08:00:00Z",
};

// Past its expiry too, but its grant CAN renew: the client repairs this on its
// next call. Reading the expiry alone would bury a perfectly live connector.
const RENEWING = {
  ...CONNECTED,
  id: "pp-renewing",
  expires_at: "2026-07-30T08:00:00Z",
  connection: { ...CONNECTED.connection, renewable: true },
};

// One backend for both cards, since they share the ["passports"] read.
// `connectorEnabled: false` answers discovery with the 404 an installation
// serving no /mcp routes produces.
function backend(opts: {
  passports?: unknown[];
  connectorEnabled?: boolean;
  onDelete?: (id: string) => void;
  keepRevoked?: boolean;
  reachable?: string[];
}) {
  const passports = [...(opts.passports ?? [MINTED, CONNECTED])];
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input instanceof Request ? input.url : input);
    // openapi-fetch hands the whole call over as a Request; the plain fetch
    // the connector discovery makes passes a string and an init instead.
    const method =
      input instanceof Request ? input.method : (init?.method ?? "GET");
    if (url.includes("/.well-known/oauth-protected-resource")) {
      return opts.connectorEnabled === false
        ? jsonResponse({ type: "about:blank" }, 404)
        : jsonResponse({
            resource: "https://crm.acme.test/mcp",
            authorization_servers: ["https://crm.acme.test"],
          });
    }
    if (/\/passports\/[^/]+$/.test(url) && method === "DELETE") {
      const id = url.split("/passports/")[1];
      opts.onDelete?.(id);
      // The server really does stop returning the row (the grant cascade
      // revokes it and the list collapses to the newest per grant), so the
      // fixture has to as well. A mock that kept serving the deleted row would
      // let a broken refetch — or a row that never leaves the list — pass.
      const at = passports.findIndex((p) => (p as { id: string }).id === id);
      if (at !== -1 && opts.keepRevoked) {
        passports[at] = {
          ...(passports[at] as object),
          revoked_at: "2026-08-03T09:00:00Z",
        };
      } else if (at !== -1) {
        passports.splice(at, 1);
      }
      return new Response(null, { status: 204 });
    }
    if (url.includes("/passports")) {
      return jsonResponse({
        data: passports,
        reachable_areas: opts.reachable ?? ["business"],
        page: { next_cursor: null, has_more: false },
      });
    }
    if (url.endsWith("/v1/me")) {
      return jsonResponse({
        user: { email: "ada@acme.test" },
        roles: ["admin"],
        teams: [],
      });
    }
    return jsonResponse({
      data: [],
      page: { next_cursor: null, has_more: false },
    });
  });
}

const render = (ui: ReactNode) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
};

// One connection, scopes swapped in by the caller — for cases that only care
// what the chip row reads as, not any of the other connection facts.
function renderConnectedAgents(opts: { scopes: string[] }) {
  vi.stubGlobal(
    "fetch",
    backend({ passports: [{ ...CONNECTED, scopes: opts.scopes }] }),
  );
  render(<ConnectedAgentsCard />);
}

// Each row's verb sits in its menu, which mounts its items on first open.
async function openActions(client: string) {
  await userEvent.click(
    await screen.findByRole("button", { name: `Actions for ${client}` }),
  );
}

describe("ConnectedAgentsCard", () => {
  it("names each scope the way the consent screen named it", async () => {
    renderConnectedAgents({ scopes: ["read", "enrich"] });
    // A human who ticked "Use AI and buy data" cannot map a raw "enrich" chip
    // back to the decision they made.
    expect(
      await screen.findByText(englishCopy["passport.scope.read"]),
    ).toBeTruthy();
    expect(screen.getByText(englishCopy["passport.scope.enrich"])).toBeTruthy();
    expect(screen.queryByText("enrich")).toBeNull();
  });

  it("names a connection by its client, never the raw client id its label carries", async () => {
    vi.stubGlobal("fetch", backend({}));
    render(<ConnectedAgentsCard />);
    await waitFor(() => expect(screen.getByText("Claude Code")).toBeTruthy());
    expect(screen.queryByText(CONNECTED.label)).toBeNull();
    // The grant's age, not the current credential's: the passport was minted
    // on the 20th, the connection made on the 2nd.
    expect(screen.getByText(/Connected 02\/07\/2026/)).toBeTruthy();
  });

  it("dates the grant and the deadline on the reader's own clock", async () => {
    // Both instants fall on a DIFFERENT calendar day in Berlin than on the US
    // west coast, so a zone other than the reader's cannot pass by
    // coincidence:
    //   connected_at 00:30 UTC  → 2 July in Berlin, 1 July in Los Angeles
    //   expires_at   00:00 UTC  → 31 Dec in Berlin, 30 Dec in Los Angeles
    pretendViewerZone("America/Los_Angeles");
    vi.stubGlobal(
      "fetch",
      backend({
        passports: [
          {
            ...CONNECTED,
            expires_at: "2026-12-31T00:00:00Z",
            connection: {
              ...CONNECTED.connection,
              connected_at: "2026-07-02T00:30:00Z",
            },
          },
        ],
      }),
    );
    render(<ConnectedAgentsCard />);
    // Every time is shown in the reader's own zone (#7894).
    expect(await screen.findByText(/Connected 01\/07\/2026/)).toBeTruthy();
    expect(screen.queryByText(/Connected 02\/07\/2026/)).toBeNull();
    expect(screen.getByText(/Expires 30\/12\/2026/)).toBeTruthy();
    expect(screen.queryByText(/Expires 31\/12\/2026/)).toBeNull();
  });

  // A renewable connection outlives its credential: its date is a renewal.
  it("reads a live renewable connection's date as when it renews, not when it expires", async () => {
    vi.stubGlobal(
      "fetch",
      backend({
        passports: [
          {
            ...CONNECTED,
            connection: { ...CONNECTED.connection, renewable: true },
          },
        ],
      }),
    );
    render(<ConnectedAgentsCard />);
    expect(await screen.findByText("Renews by 20/08/2036")).toBeTruthy();
    expect(screen.getByText(/· Renews by 20\/08\/2036/)).toBeTruthy();
    expect(screen.queryByText(/Expires 20\/08\/2036/)).toBeNull();
  });

  it("leaves a minted passport out, however its label is spelled", async () => {
    vi.stubGlobal("fetch", backend({}));
    render(<ConnectedAgentsCard />);
    await waitFor(() => expect(screen.getByText("Claude Code")).toBeTruthy());
    expect(screen.queryByText(MINTED.label)).toBeNull();
  });

  it("says no AI tool is connected rather than showing a bare empty state", async () => {
    vi.stubGlobal("fetch", backend({ passports: [MINTED] }));
    render(<ConnectedAgentsCard />);
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["agents.noneConnected"]),
      ).toBeTruthy(),
    );
  });

  // A credential that ran out ends the connection just as surely as a revoke,
  // and only one of the two writes a column. Reading revoked_at alone left an
  // expired connection reading as live, with a Disconnect button aimed at a
  // credential that had already stopped working.
  it("reports a connection whose credential expired as ended, not as live", async () => {
    // The clock is pinned rather than read: "expired" is a comparison against
    // now, and a test that let the real clock decide it would pass today and
    // fail on the fixture's own expiry date.
    vi.setSystemTime(new Date("2026-08-03T09:00:00Z"));
    try {
      vi.stubGlobal("fetch", backend({ passports: [LAPSED] }));
      render(<ConnectedAgentsCard />);
      // Scoped to the row: "Claude Code" also labels the connect guide's own
      // command, and a bare text query would match either.
      await vi.waitFor(() =>
        expect(
          document.querySelector('[data-testid="connection-pp-lapsed"]'),
        ).toBeTruthy(),
      );
      expect(screen.getByText(englishCopy["agents.lapsed"])).toBeTruthy();
      // The column and the folded caption both say it is over, never "Expires".
      expect(screen.getAllByText(/^Expired 30\/07\/2026$/)).toHaveLength(1);
      expect(screen.getByText(/· Expired 30\/07\/2026/)).toBeTruthy();
      expect(screen.queryByText(/Expires 30\/07\/2026/)).toBeNull();
      await openActions("Claude Code");
      // No Disconnect: it would aim at a credential that is already gone. The
      // grant beneath it is still live, so the way to end that for good stays.
      expect(screen.queryByRole("button", { name: /^Disconnect/ })).toBeNull();
      expect(
        screen.getByRole("button", {
          name: "End connection to Claude Code",
        }),
      ).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  // The distinction the expiry alone cannot make. A grant with offline_access
  // mints its own replacement, so its credential turning over is a renewal, not
  // an ending — treating every expiry as terminal reports live connectors as
  // dead and takes away the control that ends them.
  it("reports an expired but renewable connection as renewing, and keeps it actionable", async () => {
    vi.setSystemTime(new Date("2026-08-03T09:00:00Z"));
    try {
      vi.stubGlobal("fetch", backend({ passports: [RENEWING] }));
      render(<ConnectedAgentsCard />);
      await vi.waitFor(() =>
        expect(
          document.querySelector('[data-testid="connection-pp-renewing"]'),
        ).toBeTruthy(),
      );
      expect(screen.getByText("Renewing")).toBeTruthy();
      // Regex, not an exact string: the phrase carries a formatted date, so an
      // exact-match query would miss "credential expired 30/07/2026" and pass
      // against the very contradiction this asserts is gone. A renewing row
      // says nothing about the expiry at all — the badge is the whole state.
      expect(screen.queryByText(/Expired \d/)).toBeNull();
      expect(screen.queryByText(/Expires \d/)).toBeNull();
      // Still the human's to end, and still by Disconnect.
      await openActions("Claude Code");
      expect(
        screen.getByRole("button", { name: "Disconnect Claude Code" }),
      ).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("names the client in each row's accessible action, so two connections are told apart", async () => {
    vi.stubGlobal("fetch", backend({}));
    render(<ConnectedAgentsCard />);
    await waitFor(() => expect(screen.getByText("Claude Code")).toBeTruthy());
    await openActions("Claude Code");
    expect(
      screen.getByRole("button", { name: "Disconnect Claude Code" }),
    ).toBeTruthy();
  });

  it("disconnects through the connection's own credential, and warns that the whole connection ends", async () => {
    const deleted: string[] = [];
    vi.stubGlobal("fetch", backend({ onDelete: (id) => deleted.push(id) }));
    render(<ConnectedAgentsCard />);
    await waitFor(() => expect(screen.getByText("Claude Code")).toBeTruthy());

    // The row's verb names the client it would disconnect; the confirm inside
    // the dialog names the act alone. Two buttons reading "Disconnect" one
    // dialog apart are ambiguous for a reader and for a name-based query, so
    // the query below is the one that proves they are still separable.
    await openActions("Claude Code");
    const opener = screen.getByRole("button", {
      name: "Disconnect Claude Code",
    });
    expect(opener.textContent).toBe("Disconnect");
    await userEvent.click(opener);
    expect(screen.getByText(/ends the whole connection/)).toBeTruthy();
    const dialog = screen.getByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );

    await waitFor(() => expect(deleted).toEqual([CONNECTED.id]));
    // The DELETE firing is not the claim — the row leaving the list is. Without
    // this the test passes on a refetch that never happens.
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["agents.noneConnected"]),
      ).toBeTruthy(),
    );
    expect(document.querySelector('[data-testid^="connection-"]')).toBeNull();
  });

  // Ending a connection removes the row the confirm was opened from, so there is
  // no opener left to hand focus back to: without a named target focus falls to
  // <body> and the next Tab restarts at the top of the page.
  it("leaves focus in the connections list after a disconnect, not on the document", async () => {
    vi.stubGlobal("fetch", backend({}));
    render(<ConnectedAgentsCard />);
    await waitFor(() => expect(screen.getByText("Claude Code")).toBeTruthy());

    await openActions("Claude Code");
    const opener = screen.getByRole("button", {
      name: "Disconnect Claude Code",
    });
    await userEvent.click(opener);
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );

    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["agents.noneConnected"]),
      ).toBeTruthy(),
    );
    expect(opener.isConnected).toBe(false);
    // The region that held the row, which now reads back what is left — the
    // question somebody who just disconnected a client has next.
    const landed = document.activeElement;
    if (!(landed instanceof HTMLElement)) {
      throw new Error("focus left the document entirely after the disconnect");
    }
    expect(landed).not.toBe(document.body);
    expect(landed.textContent).toContain(englishCopy["agents.noneConnected"]);
  });
});

describe("ConnectedAgentsCard: disconnected tools", () => {
  const DISCONNECTED = {
    ...CONNECTED,
    id: "pp-disconnected",
    revoked_at: "2026-08-01T08:00:00Z",
    connection: { ...CONNECTED.connection, client_name: "Old Gemini" },
  };

  it("keeps a disconnected tool out of sight until asked for, and a lapsed one in view", async () => {
    vi.stubGlobal(
      "fetch",
      backend({ passports: [CONNECTED, LAPSED, DISCONNECTED] }),
    );
    render(<ConnectedAgentsCard />);

    const toggle = await screen.findByRole("button", {
      name: "Show 1 disconnected tool",
    });
    expect(screen.queryByText("Old Gemini")).toBeNull();
    expect(screen.getByTestId("connection-pp-lapsed")).toBeTruthy();

    const user = userEvent.setup();
    await user.click(toggle);
    expect(await screen.findByText("Old Gemini")).toBeTruthy();
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["agents.hideDisconnected"],
      }),
    );
    expect(screen.queryByText("Old Gemini")).toBeNull();
  });

  it("lets a tool disconnected from this view be hidden, even when it is the only one", async () => {
    vi.stubGlobal(
      "fetch",
      backend({ passports: [CONNECTED], keepRevoked: true }),
    );
    render(<ConnectedAgentsCard />);
    const user = userEvent.setup();
    await openActions("Claude Code");
    await user.click(
      screen.getByRole("button", { name: "Disconnect Claude Code" }),
    );
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByText("Claude Code")).toBeTruthy();

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["agents.hideDisconnected"],
      }),
    );
    expect(screen.queryByText("Claude Code")).toBeNull();
    expect(
      screen.getByRole("button", { name: "Show 1 disconnected tool" }),
    ).toBeTruthy();
  });

  it("says no tool is connected when every tool is disconnected, and still offers them", async () => {
    vi.stubGlobal("fetch", backend({ passports: [DISCONNECTED] }));
    render(<ConnectedAgentsCard />);

    await screen.findByRole("button", { name: "Show 1 disconnected tool" });
    expect(screen.getByText(englishCopy["agents.noneConnected"])).toBeTruthy();
    expect(screen.queryByText("Old Gemini")).toBeNull();
  });
});

describe("the two passport cards on AI access", () => {
  it("keeps a connection out of the passports a human may lend", async () => {
    vi.stubGlobal("fetch", backend({}));
    render(<SettingsScreen route={settingsAddress("agents")} />);
    await waitFor(() => expect(screen.getByText("Claude Code")).toBeTruthy());
    // The minted passport is listed as lendable...
    const passports = document.querySelector('[data-passport="pp-minted"]');
    expect(passports).toBeTruthy();
    // ...and the connection is not, because it is not the human's to lend.
    expect(
      document.querySelector('[data-passport="pp-connection"]'),
    ).toBeNull();
    expect(
      document.querySelector('[data-testid="connection-pp-connection"]'),
    ).toBeTruthy();
  });
});

describe("ConnectedAgentsCard focus after a disconnect", () => {
  it("hands focus back to the ended connection's own row while it stays listed", async () => {
    const second = {
      ...CONNECTED,
      id: "pp-second",
      connection: { ...CONNECTED.connection, client_name: "Gemini CLI" },
    };
    vi.stubGlobal(
      "fetch",
      backend({ passports: [CONNECTED, second], keepRevoked: true }),
    );
    render(<ConnectedAgentsCard />);
    await openActions("Gemini CLI");
    await userEvent.click(
      screen.getByRole("button", { name: "Disconnect Gemini CLI" }),
    );
    await userEvent.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Disconnect",
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(
      document.querySelector('[data-connection="pp-second"]'),
    );
    expect(screen.getByText(englishCopy["agents.disconnected"])).toBeTruthy();
  });
});

describe("ConnectedAgentsCard: work areas", () => {
  const AREAS = ["business", "admin_settings", "own_account"];

  it("lists each connection's areas and offers to change them until it ends", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      backend({
        passports: [
          { ...RENEWING, areas: { mode: "custom", areas: ["business"] } },
          { ...LAPSED, areas: { mode: "all", areas: [] } },
        ],
        reachable: AREAS,
      }),
    );
    render(<ConnectedAgentsCard />);
    const [renewing, lapsed] = await screen.findAllByRole("button", {
      name: "Actions for Claude Code",
    });
    if (!(renewing && lapsed)) {
      throw new Error("each connection has its own menu");
    }
    const renewingRow = renewing.closest("tr");
    const lapsedRow = lapsed.closest("tr");
    if (!(renewingRow && lapsedRow)) {
      throw new Error("each menu sits in its connection's row");
    }
    expect(within(renewingRow).getByText("Sales work")).toBeTruthy();
    expect(within(lapsedRow).getByText("All areas")).toBeTruthy();

    await user.click(lapsed);
    expect(
      screen.queryByRole("button", { name: "Change areas for Claude Code" }),
    ).toBeNull();
    await user.click(renewing);
    await user.click(
      await screen.findByRole("button", {
        name: "Change areas for Claude Code",
      }),
    );
    expect(
      await screen.findByRole("dialog", {
        name: englishCopy["passportAreas.open"],
      }),
    ).toBeTruthy();
  });

  it("has no Areas column for a role that reaches one area", async () => {
    vi.stubGlobal("fetch", backend({ passports: [CONNECTED] }));
    render(<ConnectedAgentsCard />);
    await screen.findByText("Claude Code");
    expect(screen.queryByRole("columnheader", { name: "Areas" })).toBeNull();
  });
});
