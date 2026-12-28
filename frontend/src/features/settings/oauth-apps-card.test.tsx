/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { jsonResponse } from "../../testing/company.fixtures";
import { meFixture } from "../../testing/mefixture";
import { OAuthAppsCard } from "./oauth-apps-card";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type ConnectorApp = components["schemas"]["ConnectorApp"];

const GOOGLE_ID = "804215663017-brandtcrm.apps.googleusercontent.com";
const ENTRA_ID = "6d1e9b52-4c7a-4e0f-9a31-2b8f5c0d7e14";
const DIRECTORY = "9b0c3a71-58e2-4d16-b7a4-0f3e6c21d985";

function app(
  provider: ConnectorApp["provider"],
  source: ConnectorApp["source"],
  tenant?: string,
): ConnectorApp {
  return {
    provider,
    configured: source !== "none",
    client_id:
      source === "none" ? "" : provider === "google" ? GOOGLE_ID : ENTRA_ID,
    ...(tenant === undefined ? {} : { tenant }),
    source,
    locks:
      source === "environment"
        ? [
            {
              key: `capture.${provider}_app`,
              origin: { source: "env", name: "MARGINCE_APP_CLIENT_ID" },
            },
          ]
        : [],
    redirect_uris: [
      {
        purpose: "mailbox_connect",
        url: `https://api.acme.test/v1/connectors/${provider}/callback`,
      },
    ],
  };
}

function mount(
  google: ConnectorApp,
  microsoft: ConnectorApp,
  canManage = true,
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url).pathname;
      if (url.endsWith("/me")) {
        return jsonResponse(
          meFixture({
            allow: {
              capture_settings: canManage ? ["read", "update"] : ["read"],
            },
          }),
        );
      }
      return jsonResponse(url.endsWith("/google") ? google : microsoft);
    }),
  );
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const Wrap = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
  render(<OAuthAppsCard />, { wrapper: Wrap });
}

// The row a vendor's name heads, so a test reads one vendor's facts only.
async function row(name: string): Promise<HTMLElement> {
  const heading = await screen.findByRole("heading", { name });
  const found = heading.closest<HTMLElement>(".provider-row");
  if (!found) {
    throw new Error(`no provider row holds the ${name} heading`);
  }
  return found;
}

describe("the Google and Microsoft apps card", () => {
  // The three sources are three answers: `configured` alone cannot tell a
  // stored app from one this installation's configuration supplies.
  it("names where each app comes from", async () => {
    mount(app("google", "stored"), app("microsoft", "environment"));
    const google = await row("Google app");
    expect(within(google).getByText("Set up")).toBeTruthy();
    expect(within(google).getByText(`Client ${GOOGLE_ID}`)).toBeTruthy();
    const microsoft = await row("Microsoft app");
    expect(
      within(microsoft).getByText(englishCopy["oauthApp.status.environment"]),
    ).toBeTruthy();
    expect(
      within(microsoft).getByText(
        `Client ${ENTRA_ID}, from this installation’s configuration`,
      ),
    ).toBeTruthy();
  });

  // Only Meta's row says App ID, in its dashboard's words; these keep Client.
  it("names a stored Google or Microsoft app by its client, never an App ID", async () => {
    mount(app("google", "stored"), app("microsoft", "stored"));
    for (const [name, id] of [
      ["Google app", GOOGLE_ID],
      ["Microsoft app", ENTRA_ID],
    ] as const) {
      const found = await row(name);
      expect(
        within(found).getByText(
          englishCopy["oauthApp.clientLine"].replace("{clientId}", id),
        ),
      ).toBeTruthy();
      expect(found.textContent).not.toContain(
        englishCopy["oauthApp.appIdLine"].replace("{clientId}", ""),
      );
    }
  });

  it("heads each vendor's row one level under the card's title", async () => {
    mount(app("google", "none"), app("microsoft", "stored"));
    for (const name of ["Google app", "Microsoft app"])
      expect(
        await screen.findByRole("heading", { name, level: 3 }),
      ).toBeTruthy();
  });

  it("says an app is not set up, and who it is for", async () => {
    mount(app("google", "none"), app("microsoft", "stored"));
    const google = await row("Google app");
    expect(within(google).getByText("Not set up")).toBeTruthy();
    expect(
      within(google).getByText(englishCopy["oauthApp.google.for"]),
    ).toBeTruthy();
    expect(
      within(google).getByRole("button", {
        name: englishCopy["oauthApp.google.setUp"],
      }),
    ).toBeTruthy();
  });

  // Nobody can connect mail until one vendor has an app, and that is the
  // finding the card leads with.
  it("reads Needs setup, and warns, only when neither vendor has an app", async () => {
    mount(app("google", "none"), app("microsoft", "none"));
    expect(await screen.findByText("Needs setup")).toBeTruthy();
    expect(screen.getByText(englishCopy["oauthApps.noneTitle"])).toBeTruthy();
    expect(screen.queryByText("Ready")).toBeNull();
  });

  it("reads Ready as soon as one vendor has an app", async () => {
    mount(app("google", "none"), app("microsoft", "environment"));
    expect(await screen.findByText("Ready")).toBeTruthy();
    expect(screen.queryByText("Needs setup")).toBeNull();
    expect(screen.queryByText(englishCopy["oauthApps.noneTitle"])).toBeNull();
  });

  // The pin decides who may connect, wherever the app came from, so it is
  // shown for a configuration-supplied app too.
  it("shows the directory a Microsoft app is limited to", async () => {
    mount(app("google", "none"), app("microsoft", "environment", DIRECTORY));
    const microsoft = await row("Microsoft app");
    expect(
      within(microsoft).getByText(
        `Limited to your company directory ${DIRECTORY}`,
      ),
    ).toBeTruthy();
  });

  // The installation's own app wins over a stored one and refuses every edit.
  // So the row names where it is set and offers no verb that would be ignored.
  it("locks a configuration-supplied app and names where it is set", async () => {
    mount(app("google", "none"), app("microsoft", "environment"));
    const microsoft = await row("Microsoft app");
    expect(
      within(microsoft).getByText(
        "Set by MARGINCE_APP_CLIENT_ID (environment). Change it there.",
      ),
    ).toBeTruthy();
    expect(
      within(microsoft).queryByRole("button", { name: "Use your own app" }),
    ).toBeNull();
    expect(
      within(microsoft).queryByRole("button", { name: "Remove app" }),
    ).toBeNull();
    // Its one verb stands as a square of its own, not a menu of one row.
    expect(
      within(microsoft).getByRole("button", {
        name: new RegExp(`^${englishCopy["oauthApp.menu.showRedirects"]}, `),
      }),
    ).toBeTruthy();
  });

  // Only a stored app can be replaced or removed, so its verbs live in a menu.
  it("puts a stored app's verbs in its menu, with Remove last", async () => {
    const user = userEvent.setup();
    mount(app("google", "stored"), app("microsoft", "none"));
    await user.click(
      await screen.findByRole("button", {
        name: "More actions for the Google app",
      }),
    );
    expect(
      await screen.findByRole("button", {
        name: englishCopy["oauthApp.menu.showRedirects"],
      }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", {
        name: englishCopy["oauthApp.menu.replace"],
      }),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Remove app" }));
    expect(
      await screen.findByRole("dialog", {
        name: englishCopy["oauthApp.google.removeConfirmTitle"],
      }),
    ).toBeTruthy();
  });

  it("opens the setup drawer from Set up", async () => {
    const user = userEvent.setup();
    mount(app("google", "none"), app("microsoft", "none"));
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["oauthApp.google.setUp"],
      }),
    );
    expect(
      await screen.findByRole("dialog", {
        name: englishCopy["oauthApp.drawer.google.title"],
      }),
    ).toBeTruthy();
  });

  it("offers no Set up to a reader who cannot change apps, and says why once", async () => {
    mount(app("google", "none"), app("microsoft", "none"), false);
    expect(
      await screen.findAllByText(englishCopy["oauthApp.noWriteReason"]),
    ).toHaveLength(1);
    await row(englishCopy["oauthApp.google.title"]);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("leaves that reader a stored app's redirect addresses, as the row's one verb", async () => {
    const user = userEvent.setup();
    mount(app("google", "stored"), app("microsoft", "none"), false);
    await user.click(
      await screen.findByRole("button", {
        name: "Show redirect addresses, Google app",
      }),
    );
    expect(await screen.findByRole("dialog")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Remove app" })).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["oauthApp.menu.replace"],
      }),
    ).toBeNull();
  });
});
