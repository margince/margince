/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { composeStories } from "@storybook/react-vite";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { BusinessAccountsPanel } from "./connectors.business";
import { metaAccess } from "./connectors.metaaccess";
import * as stories from "./connectors.whatsappreconnect.stories";

const { EndingAndEnded } = composeStories(stories);

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
const DAY = 24 * 60 * 60 * 1000;
const dialog = "https://meta.example/dialog/oauth?state=signed";

// Instants around a fixed clock, so the row reads the same on any day.
const NOW = new Date("2026-09-15T12:00:00Z");
function at(days: number) {
  return new Date(Date.now() + days * DAY).toISOString();
}
function signupNumber(warnsInDays: number, endsInDays: number) {
  return {
    id: "c1",
    displayPhoneNumber: "+49 30 1",
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
    lastReceivedAt: at(-1),
    tokenWarnsAt: at(warnsInDays),
    tokenExpiresAt: at(endsInDays),
  };
}

function mount(
  options: {
    accounts?: unknown[];
    landing?: string;
    configId?: string;
    grants?: ("read" | "create" | "update" | "delete")[];
    renewal?: "renews" | "entered_by_hand" | "own_app";
  } = {},
) {
  globalThis.location.hash = options.landing
    ? `#/settings/integrations/telegram?whatsapp_signup=${options.landing}`
    : "#/settings/integrations/telegram";
  const writes: { path: string; body: unknown }[] = [];
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      const json = (body: unknown, status = 200) =>
        new Response(JSON.stringify(body), {
          status,
          headers: { "Content-Type": "application/json" },
        });
      if (path.endsWith("/me"))
        return json(
          meFixture({
            allow: {
              channel_connection: options.grants ?? [
                "read",
                "create",
                "update",
                "delete",
              ],
            },
          }),
        );
      if (path.endsWith("/teams")) return json({ data: [team], page: {} });
      if (path.endsWith("/oauth-apps/meta"))
        return json({
          provider: "meta",
          configured: true,
          client_id: "meta-app",
          source: "stored",
          redirect_uris: [],
          config_id: options.configId ?? "cfg",
        });
      if (path.endsWith("/signup/numbers"))
        return json({
          data: [
            {
              wabaId: "w1",
              number: { id: "p1", displayPhoneNumber: "+49 30 1" },
              connectionId: "c1",
              ...(options.renewal ? { renewal: options.renewal } : {}),
            },
          ],
        });
      if (path.endsWith("/channel-connections/whatsapp"))
        return json({ data: options.accounts ?? [] });
      if (request.method === "GET") return json({ data: [] });
      const body = await request.json();
      writes.push({ path, body });
      if (path.endsWith("/signup")) return json({ authorize_url: dialog });
      return json({
        connection: { id: "c1" },
        verifyToken: "v",
        setup: {
          subscribedNow: true,
          number: { id: "p1", displayPhoneNumber: "+49 30 1" },
          platform: "cloud_api",
        },
      });
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <BusinessAccountsPanel provider="whatsapp" />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return writes;
}

async function row() {
  const name = await screen.findByRole("heading", { name: "+49 30 1" });
  const found = name.closest(".provider-row");
  if (!(found instanceof HTMLElement)) throw new Error("no row");
  return found;
}

// A sentence's words before its {date}, as the row prints them.
function wordsBefore(key: keyof typeof en) {
  return en[key].split("{date}")[0] ?? "";
}

// A sentence's words after its {date}, where the fix it names is.
function wordsAfter(key: keyof typeof en) {
  return en[key].split("{date}")[1] ?? "";
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(NOW);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("a WhatsApp number's Meta access", () => {
  it("reads lasting, ending and ended from the server's two instants", () => {
    const now = Date.now();
    expect(metaAccess({}, now)).toBe("lasting");
    expect(metaAccess(signupNumber(1, 15), now)).toBe("lasting");
    expect(metaAccess(signupNumber(-1, 13), now)).toBe("ending");
    expect(metaAccess(signupNumber(-15, -1), now)).toBe("ended");
  });

  it("shows until when Meta accepts the token, and asks nothing yet", async () => {
    mount({ accounts: [signupNumber(1, 15)] });
    const found = await row();
    await waitFor(() =>
      expect(found).toHaveTextContent(
        wordsBefore("connectors.whatsapp.accessUntil"),
      ),
    );
    expect(
      screen.queryByRole("button", {
        name: en["connectors.whatsapp.reconnect"],
      }),
    ).not.toBeInTheDocument();
  });

  it("warns ahead of the end and offers Connect with Meta again, asking the number's kind", async () => {
    const assign = vi
      .spyOn(globalThis.location, "assign")
      .mockImplementation(() => undefined);
    const writes = mount({ accounts: [signupNumber(-1, 13)] });
    const found = await row();
    expect(found).toHaveTextContent(en["connectors.whatsapp.accessEnding"]);
    expect(found).toHaveTextContent(
      wordsBefore("connectors.whatsapp.accessEndingReason"),
    );
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", {
        name: en["connectors.whatsapp.reconnect"],
      }),
    );
    // Nothing on the row proves a Cloud API number, so the admin chooses.
    for (const radio of screen.getAllByRole("radio")) {
      expect(radio).not.toBeChecked();
    }
    await user.click(
      screen.getByRole("radio", {
        name: new RegExp(en["connectors.whatsapp.signupStandard"]),
      }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.signupContinue"],
      }),
    );
    await waitFor(() => expect(assign).toHaveBeenCalledWith(dialog));
    expect(writes).toEqual([
      {
        path: "/v1/channel-connections/whatsapp/signup",
        body: { coexistence: false },
      },
    ]);
  });

  it.each([
    ["coexistence", "connectors.whatsapp.signupCoexistence", true],
    ["cloud_api", "connectors.whatsapp.signupStandard", false],
  ] as const)(
    "renews a number signed up as %s in the same kind",
    async (signupKind, label, coexistence) => {
      const assign = vi
        .spyOn(globalThis.location, "assign")
        .mockImplementation(() => undefined);
      const writes = mount({
        accounts: [{ ...signupNumber(-1, 13), signupKind, lastEchoAt: at(-2) }],
      });
      const user = userEvent.setup({ delay: null });
      await user.click(
        await screen.findByRole("button", {
          name: en["connectors.whatsapp.reconnect"],
        }),
      );
      expect(
        screen.getByRole("radio", {
          name: new RegExp(en[label]),
        }),
      ).toBeChecked();
      await user.click(
        screen.getByRole("button", {
          name: en["connectors.whatsapp.signupContinue"],
        }),
      );
      await waitFor(() => expect(assign).toHaveBeenCalledWith(dialog));
      expect(writes).toEqual([
        {
          path: "/v1/channel-connections/whatsapp/signup",
          body: { coexistence },
        },
      ]);
    },
  );

  it.each([
    [-1, 13, "connectors.whatsapp.accessEndingAskReason"],
    [-15, -1, "connectors.whatsapp.accessEndedAskReason"],
  ] as const)(
    "tells a reader who may not connect to ask an admin (warns %i, ends %i)",
    async (warns, ends, key) => {
      mount({
        accounts: [signupNumber(warns, ends)],
        grants: ["read", "update"],
      });
      const found = await row();
      expect(found).toHaveTextContent(wordsAfter(key));
      expect(found).not.toHaveTextContent(
        wordsAfter(
          ends < 0
            ? "connectors.whatsapp.accessEndedReason"
            : "connectors.whatsapp.accessEndingReason",
        ),
      );
      expect(
        screen.queryByRole("button", {
          name: en["connectors.whatsapp.reconnect"],
        }),
      ).not.toBeInTheDocument();
    },
  );

  it("reads as ended once Meta's end has passed, with the same one fix", async () => {
    mount({
      accounts: [{ ...signupNumber(-15, -1), status: "reauth_required" }],
    });
    const found = await row();
    expect(found).toHaveTextContent(en["connectors.whatsapp.accessEnded"]);
    expect(found).toHaveTextContent(
      wordsBefore("connectors.whatsapp.accessEndedReason"),
    );
    expect(
      await screen.findByRole("button", {
        name: en["connectors.whatsapp.reconnect"],
      }),
    ).toBeVisible();
    // Meta's refusal names Connect with Meta again, not Replace credentials.
    expect(
      screen.queryByRole("button", {
        name: en["connectors.business.replaceCredentials"],
      }),
    ).not.toBeInTheDocument();
  });

  it("never warns for a number whose token was pasted by hand", async () => {
    const { tokenWarnsAt, tokenExpiresAt, ...pasted } = signupNumber(-1, 13);
    mount({ accounts: [pasted] });
    const found = await row();
    expect(found).not.toHaveTextContent(en["connectors.whatsapp.accessEnding"]);
    expect(found).not.toHaveTextContent(
      wordsBefore("connectors.whatsapp.accessUntil"),
    );
    expect(
      screen.queryByRole("button", {
        name: en["connectors.whatsapp.reconnect"],
      }),
    ).not.toBeInTheDocument();
  });

  it("renews a connected number picked after Meta's login without asking for its readers", async () => {
    const writes = mount({
      landing: "ready",
      accounts: [signupNumber(-1, 13)],
    });
    const user = userEvent.setup({ delay: null });
    await user.click(await screen.findByRole("radio", { name: /\+49 30 1/ }));
    expect(
      screen.getByText(en["connectors.whatsapp.signupRenews"]),
    ).toBeVisible();
    expect(
      screen.queryByRole("combobox", {
        name: en["sharedMailboxes.readerTeam"],
      }),
    ).not.toBeInTheDocument();
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.signupConnect"],
      }),
    );
    await waitFor(() =>
      expect(writes).toEqual([
        {
          path: "/v1/channel-connections/whatsapp/signup/connect",
          body: { wabaId: "w1", phoneNumberId: "p1", renewsConnectionId: "c1" },
        },
      ]),
    );
  });

  it.each([
    ["entered_by_hand", "connectors.whatsapp.signupEnteredByHand"],
    ["own_app", "connectors.whatsapp.signupOwnApp"],
  ] as const)(
    "refuses to renew a number marked %s in the pick, and says why",
    async (renewal, reason) => {
      const writes = mount({
        landing: "ready",
        accounts: [signupNumber(-1, 13)],
        renewal,
      });
      const radio = await screen.findByRole("radio", { name: /\+49 30 1/ });
      expect(radio).toBeDisabled();
      expect(radio).toHaveAccessibleName(new RegExp(en[reason]));
      const user = userEvent.setup({ delay: null });
      await user.click(radio);
      expect(radio).not.toBeChecked();
      expect(
        screen.queryByRole("button", {
          name: en["connectors.whatsapp.signupConnect"],
        }),
      ).toBeNull();
      expect(
        screen.queryByRole("combobox", {
          name: en["sharedMailboxes.readerTeam"],
        }),
      ).toBeNull();
      expect(writes).toHaveLength(0);
    },
  );

  it("draws the story's three numbers: lasting, ending and ended", async () => {
    render(<EndingAndEnded />);
    expect(
      await screen.findByText(en["connectors.whatsapp.accessEnding"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["connectors.whatsapp.accessEnded"]),
    ).toBeVisible();
    expect(
      screen.getAllByRole("button", {
        name: en["connectors.whatsapp.reconnect"],
      }),
    ).toHaveLength(2);
  });
});
