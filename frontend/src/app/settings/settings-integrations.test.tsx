/** @vitest-environment happy-dom */
import { cleanup, screen, within } from "@testing-library/react";
import {
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { jsonResponse, renderSettings } from "../../testing/settings.testkit";
import { SETTINGS_PAGE_VIEWS } from "./settings";

// The two entries one Connections tab became: the CONTACT's mailbox and network
// on Connections, the INSTALLATION's outside wiring on Integrations. Each page
// has to carry its own half and none of the other's — a relabelling would pass
// any claim that only ever looked at one of them.

// These cases check page contents; await their real code loaders before
// starting the DOM wait budget. Loading and retry have their own suite.
beforeAll(async () => {
  await Promise.all([
    SETTINGS_PAGE_VIEWS.connections.drawn({ tab: "" }),
    SETTINGS_PAGE_VIEWS.integrations.drawn({ tab: "" }),
  ]);
});

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

// The installation's outside wiring sits on Integrations: one shared provider
// key and one set of outbound subscriptions. The personal mailbox and LinkedIn
// network that used to share the entry are on Connections, and neither page
// carries the other's cards.
function wiringSettingsBackend(opts: { roles: string[]; allow?: GrantSpec }) {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    if (url.endsWith("/v1/me")) {
      const me = meFixture({ roles: opts.roles, allow: opts.allow ?? {} });
      return jsonResponse({
        ...me,
        user: { ...me.user, email: "ada@acme.test" },
      });
    }
    if (url.endsWith("/v1/messenger/service"))
      return jsonResponse({ providers: [] });
    const provider = new URL(url).pathname.split("/")[3];
    if (url.includes("/v1/messenger/") && url.endsWith("/identity"))
      return jsonResponse({ provider, state: "needs_consent" });
    if (url.includes("/v1/messenger/") && url.endsWith("/setup"))
      return jsonResponse({
        provider,
        configured: false,
        callback_url: "",
        participant_scopes: [],
      });
    if (url.includes("/v1/installation/oauth-apps/"))
      return jsonResponse({
        provider,
        configured: false,
        client_id: "",
        source: "none",
        redirect_uris: [],
      });
    return jsonResponse({
      data: [],
      page: { next_cursor: null, has_more: false },
    });
  });
}

// The term of the Integrations predicate, granted wherever a case needs the
// entry to be OPEN — so an absent card on it can only mean the card is elsewhere.
//
// The WRITE, because that is what the page asks: every seeded role reads the
// object, and gating the page on the read put the installation's outside wiring
// in front of a rep who could only look at it. These cases are about what the
// page renders, so they hold the grant that reaches it.
const WIRING_WRITES: GrantSpec = {
  webhook_subscription: ["read", "create", "update"],
};

describe("SettingsScreen connections and integrations tabs", () => {
  // A retired id is what a bookmark still carries: the audit trail was an entry
  // of its own before it moved onto Privacy & retention, so `#/settings/audit` names
  // nothing. It has to land on the first entry this principal can see rather than
  // on a blank screen. The wiring reads are granted so Integrations is genuinely
  // open — a fallback that happens because an entry is hidden proves nothing
  // about a route id that no longer exists.
  it("shows the boundary when the route names a retired entry", async () => {
    vi.stubGlobal(
      "fetch",
      wiringSettingsBackend({ roles: ["admin"], allow: WIRING_WRITES }),
    );
    renderSettings("audit");
    // A page this reader may not open says so, and the address stays as typed.
    // It used to render Account and rewrite the URL to match, which left a
    // reader with no way to tell a shared link had gone somewhere else.
    expect(
      await screen.findByText(/no access to this settings page/i),
    ).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Profile" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Webhooks" })).toBeNull();
  });

  // The split, from both sides. One entry used to hold a rep's own mailbox and
  // the installation's webhooks together, which is why it could carry no honest
  // predicate: any gate on it took a personal task away from whoever it hid it
  // from. The two cases below are what makes the split real rather than a
  // relabelling — each page has to carry its own half and NOT the other's, and
  // the wiring reads are granted in both so an absent card can only mean the card
  // lives on the other entry.
  it("renders the personal connections on Connections and none of the installation's wiring", async () => {
    vi.stubGlobal(
      "fetch",
      wiringSettingsBackend({ roles: ["admin"], allow: WIRING_WRITES }),
    );
    renderSettings("connections");
    // Every surface here reads a per-user seam: the connector list is scoped to
    // the calling human server-side, and the LinkedIn panel reads /me.
    expect(
      await screen.findByRole("heading", {
        name: englishCopy["settings.part.connections.mail"],
      }),
    ).toBeTruthy();
    // And nothing workspace-wide: a key everybody spends from, the
    // subscriptions everybody's writes fire and the company's messaging service.
    for (const heading of [
      "Contact data",
      "Webhooks",
      englishCopy["messenger.serviceChoice"],
    ]) {
      expect(screen.queryByRole("heading", { name: heading })).toBeNull();
    }
    // What the mailbox did with mail is the Activity tab's, and the address in
    // outgoing links is a System health reading: neither is a connection.
    for (const heading of [
      "What your connections found",
      "Links in outgoing mail",
    ]) {
      expect(screen.queryByRole("heading", { name: heading })).toBeNull();
    }
  });

  it("renders the LinkedIn network on its own Connections tab", async () => {
    vi.stubGlobal(
      "fetch",
      wiringSettingsBackend({ roles: ["admin"], allow: WIRING_WRITES }),
    );
    renderSettings("connections", "linkedin");
    expect(
      await screen.findByRole("heading", {
        name: englishCopy["linkedinReach.title"],
      }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("heading", {
        name: englishCopy["settings.part.connections.mail"],
      }),
    ).toBeNull();
  });

  it("renders what the connections found on the Activity tab", async () => {
    vi.stubGlobal("fetch", wiringSettingsBackend({ roles: ["admin"] }));
    renderSettings("connections", "activity");
    expect(
      await screen.findByRole("heading", {
        name: englishCopy["connectionOutcomes.title"],
      }),
    ).toBeTruthy();
    expect(
      screen.queryByRole("heading", {
        name: englishCopy["settings.part.connections.mail"],
      }),
    ).toBeNull();
  });

  it("renders the installation's wiring on Integrations and none of the personal connections", async () => {
    vi.stubGlobal(
      "fetch",
      wiringSettingsBackend({ roles: ["admin"], allow: WIRING_WRITES }),
    );
    renderSettings("integrations");
    expect(
      await screen.findByRole("heading", {
        name: englishCopy["settings.part.integrations.contact"],
      }),
    ).toBeTruthy();
    for (const heading of ["Mail and calendar", "LinkedIn network"]) {
      expect(screen.queryByRole("heading", { name: heading })).toBeNull();
    }
  });

  it.each([
    ["webhooks", "Webhooks"],
    ["telegram", englishCopy["messenger.serviceChoice"]],
    ["shared-mailboxes", "Shared mailboxes"],
  ])("renders %s on its own Integrations tab", async (tab, heading) => {
    vi.stubGlobal(
      "fetch",
      wiringSettingsBackend({ roles: ["admin"], allow: WIRING_WRITES }),
    );
    renderSettings("integrations", tab);
    expect(await screen.findByRole("heading", { name: heading })).toBeTruthy();
    expect(
      screen.queryByRole("heading", {
        name: englishCopy["settings.part.integrations.contact"],
      }),
    ).toBeNull();
  });
});

// The page hands the Dispact bot rows to the service card as children. They
// sit outside that card's read, so a bot stays removable when the read fails.
describe("SettingsScreen messaging accounts", () => {
  const dispactBot = {
    id: "018f3a1b-0000-7000-8000-0000000000d2",
    provider: "dispact",
    channelId: "777000222",
    channelLabel: "acme_dispact_bot",
    status: "connected",
    version: 1,
  };

  it("keeps the Dispact bot row, with its menu, when the read of the messaging service fails", async () => {
    const wiring = wiringSettingsBackend({
      roles: ["admin"],
      allow: {
        ...WIRING_WRITES,
        channel_connection: ["read", "update", "delete"],
      },
    });
    vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
      const path = new URL(String(input instanceof Request ? input.url : input))
        .pathname;
      if (path === "/v1/messenger/service")
        return jsonResponse(
          {
            status: 503,
            code: "service_unavailable",
            title: "Service unavailable",
          },
          503,
        );
      if (path === "/v1/channel-connections")
        return jsonResponse({
          data: [dispactBot],
          page: { next_cursor: null, has_more: false },
        });
      return wiring(input);
    });
    renderSettings("integrations", "telegram");
    const service = await screen.findByRole("region", {
      name: englishCopy["messenger.serviceChoice"],
    });
    expect(
      await within(service).findByRole("button", {
        name: englishCopy["common.retry"],
      }),
    ).toBeTruthy();
    const row = await within(service).findByTestId("dispact-connection");
    expect(within(row).getByText("@acme_dispact_bot")).toBeTruthy();
    expect(
      within(row).getByRole("button", {
        name: englishCopy["table.rowActions"].replace(
          "{name}",
          "@acme_dispact_bot",
        ),
      }),
    ).toBeTruthy();
  });
});
