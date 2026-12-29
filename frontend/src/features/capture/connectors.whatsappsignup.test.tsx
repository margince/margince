/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { BusinessAccountsPanel } from "./connectors.business";
import { SAFE_NUMBER_GUIDE } from "./connectors.whatsappsignup";

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
const support = { id: "018f3a1b-0000-7000-8000-0000000000e2", name: "Support" };
const number = {
  id: "p1",
  displayPhoneNumber: "+49 30 1",
  verifiedName: "Demo GmbH",
};
const secondNumber = { ...number, id: "p2", displayPhoneNumber: "+49 30 2" };
const connected = {
  id: "c1",
  displayPhoneNumber: "+49 30 1",
  status: "connected",
  readerTeamId: team.id,
  mailVisibility: "held",
};
const dialog = "https://meta.example/dialog/oauth?state=signed";
const setUpNumber = en["connectors.channel.setUpLabel"].replace(
  "{channel}",
  en["connectors.channel.whatsappNumber"],
);

function mount(
  options: {
    configId?: string;
    landing?: string;
    seatTeam?: string;
    expired?: boolean;
    /** The list shows the number connected, but another admin disconnects it. */
    disconnectedMeanwhile?: boolean;
    enteredByHandMeanwhile?: boolean;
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
              channel_connection: ["read", "create", "update", "delete"],
            },
          }),
        );
      if (path.endsWith("/teams"))
        return json({ data: [team, support], page: {} });
      if (path.endsWith("/oauth-apps/meta"))
        return json({
          provider: "meta",
          configured: true,
          client_id: "meta-app",
          source: "stored",
          redirect_uris: [],
          ...(options.configId ? { config_id: options.configId } : {}),
        });
      if (path.endsWith("/signup/numbers") && options.expired)
        return json(
          {
            status: 404,
            code: "whatsapp_signup_expired",
            title: "Not Found",
            detail: "No WhatsApp signup is waiting in this browser.",
          },
          404,
        );
      if (path.endsWith("/signup/numbers") && options.enteredByHandMeanwhile)
        return json({
          data: [
            writes.length > 0
              ? {
                  wabaId: "w1",
                  number,
                  connectionId: "c9",
                  renewal: "entered_by_hand",
                }
              : { wabaId: "w1", number },
            { wabaId: "w1", number: secondNumber },
          ],
        });
      if (path.endsWith("/signup/numbers"))
        return json({
          data: [
            options.disconnectedMeanwhile && writes.length === 0
              ? { wabaId: "w1", number, connectionId: "c9" }
              : { wabaId: "w1", number },
          ],
        });
      if (path.endsWith("/channel-connections/whatsapp"))
        return json({ data: writes.length > 0 ? [connected] : [] });
      if (request.method === "GET") return json({ data: [] });
      const body = (await request.json()) as { readerTeamId?: string };
      writes.push({ path, body });
      if (path.endsWith("/signup")) return json({ authorize_url: dialog });
      if (
        (options.disconnectedMeanwhile || options.enteredByHandMeanwhile) &&
        writes.length === 1
      )
        return json(
          {
            status: 409,
            code: "whatsapp_selection_changed",
            title: "Conflict",
          },
          409,
        );
      if (options.seatTeam && body.readerTeamId !== options.seatTeam)
        return json(
          {
            status: 409,
            code: "chat_account_readers_differ",
            title: "Conflict",
            details: { reader_team_id: options.seatTeam },
          },
          409,
        );
      return json(
        {
          connection: { id: "c1" },
          verifyToken: "v",
          setup: { subscribedNow: true, number, platform: "cloud_api" },
        },
        201,
      );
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

async function pickNumber(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole("radio", { name: /\+49 30 1/ }));
  await pickOption(
    user,
    screen.getByRole("combobox", { name: en["sharedMailboxes.readerTeam"] }),
    "Sales desk",
  );
}

/** How the step trail tells the step named `title` to a screen reader. */
function trailState(title: string) {
  const trail = screen.getByRole("list", { name: en["addChannel.progress"] });
  const step = within(trail)
    .getAllByRole("listitem")
    .find((item) => item.textContent?.includes(title));
  if (step?.getAttribute("aria-current") === "step") return "current";
  return step?.textContent?.includes(en["checklist.stepDone"])
    ? "done"
    : "open";
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("connecting WhatsApp with Meta", () => {
  it("offers Connect with Meta only once the Meta app names its configuration", async () => {
    mount();
    const user = userEvent.setup({ delay: null });
    await user.click(await screen.findByRole("button", { name: setUpNumber }));
    expect(
      await screen.findByRole("button", {
        name: en["addChannel.whatsapp.manual"],
      }),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["connectors.whatsapp.signup"] }),
    ).not.toBeInTheDocument();
  });

  async function openSignup(user: ReturnType<typeof userEvent.setup>) {
    await user.click(await screen.findByRole("button", { name: setUpNumber }));
    await user.click(
      await screen.findByRole("button", {
        name: en["connectors.whatsapp.signup"],
      }),
    );
    return within(
      screen.getByRole("dialog", {
        name: en["connectors.whatsapp.signupTitle"],
      }),
    );
  }

  it("chooses no kind of number for the admin, and Continue waits for one", async () => {
    const writes = mount({ configId: "cfg" });
    const user = userEvent.setup({ delay: null });
    const start = await openSignup(user);
    for (const radio of start.getAllByRole("radio")) {
      expect(radio).not.toBeChecked();
    }
    const go = start.getByRole("button", {
      name: en["connectors.whatsapp.signupContinue"],
    });
    expect(go).toHaveAttribute("aria-disabled", "true");
    expect(
      start.getByText(en["connectors.whatsapp.signupChooseKind"]),
    ).toBeVisible();
    await user.click(go);
    expect(writes).toHaveLength(0);
  });

  it.each([
    ["connectors.whatsapp.signupStandard", false],
    ["connectors.whatsapp.signupCoexistence", true],
  ] as const)(
    "sends the admin to Meta's login with the kind chosen: %s",
    async (choice, coexistence) => {
      const assign = vi
        .spyOn(globalThis.location, "assign")
        .mockImplementation(() => undefined);
      const writes = mount({ configId: "cfg" });
      const user = userEvent.setup({ delay: null });
      const start = await openSignup(user);
      await user.click(
        start.getByRole("radio", { name: new RegExp(en[choice]) }),
      );
      await user.click(
        start.getByRole("button", {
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

  it("warns what each kind of number costs before the admin leaves for Meta", async () => {
    mount({ configId: "cfg" });
    const user = userEvent.setup({ delay: null });
    const start = await openSignup(user);
    expect(
      start.getByRole("link", {
        name: new RegExp(en["connectors.whatsapp.signupSafeNumber"]),
      }),
    ).toHaveAttribute("href", SAFE_NUMBER_GUIDE);
    expect(
      start.queryByText(en["connectors.whatsapp.signupStandardWarning"]),
    ).not.toBeInTheDocument();

    await user.click(
      start.getByRole("radio", {
        name: new RegExp(en["connectors.whatsapp.signupStandard"]),
      }),
    );
    expect(
      start.getByText(en["connectors.whatsapp.signupStandardWarning"]),
    ).toBeVisible();

    await user.click(
      start.getByRole("radio", {
        name: new RegExp(en["connectors.whatsapp.signupCoexistence"]),
      }),
    );
    expect(
      start.getByText(en["connectors.whatsapp.signupCoexistenceWarning"]),
    ).toBeVisible();
    expect(
      start.getByText(en["connectors.whatsapp.signupCoexistenceFiled"]),
    ).toBeVisible();
    expect(
      start.queryByText(en["connectors.whatsapp.signupStandardWarning"]),
    ).not.toBeInTheDocument();
  });

  it("connects the number picked after Meta's login and goes on to the test message", async () => {
    const writes = mount({ configId: "cfg", landing: "ready" });
    const user = userEvent.setup({ delay: null });
    await pickNumber(user);
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.signupConnect"],
      }),
    );
    expect(
      await screen.findByText(
        en["addChannel.whatsapp.signupDone"].replace("{number}", "+49 30 1"),
      ),
    ).toBeVisible();
    expect(writes).toEqual([
      {
        path: "/v1/channel-connections/whatsapp/signup/connect",
        body: { wabaId: "w1", phoneNumberId: "p1", readerTeamId: team.id },
      },
    ]);
    // Meta checked the Callback URL itself, so its guide is passed by.
    expect(trailState(en["addChannel.step.webhook"])).toBe("done");
    expect(trailState(en["addChannel.step.firstMessage"])).toBe("current");
    expect(
      screen.queryByText(en["connectors.business.callbackUrl"]),
    ).not.toBeInTheDocument();
    expect(globalThis.location.hash).toContain("add_step=message");
    expect(globalThis.location.hash).not.toContain("whatsapp_signup");
  });

  it("picks the team that already reads the number again and connects with it", async () => {
    const writes = mount({
      configId: "cfg",
      landing: "ready",
      seatTeam: support.id,
    });
    const user = userEvent.setup({ delay: null });
    await pickNumber(user);
    const connect = screen.getByRole("button", {
      name: en["connectors.whatsapp.signupConnect"],
    });
    await user.click(connect);
    expect(
      await screen.findByText(
        /^Support already reads this account, so the team is set back to it/,
      ),
    ).toBeVisible();
    await user.click(connect);
    expect(
      await screen.findByText(
        en["addChannel.whatsapp.signupDone"].replace("{number}", "+49 30 1"),
      ),
    ).toBeVisible();
    expect(writes.map((write) => write.body)).toEqual([
      { wabaId: "w1", phoneNumberId: "p1", readerTeamId: team.id },
      { wabaId: "w1", phoneNumberId: "p1", readerTeamId: support.id },
    ]);
  });

  it("lists the numbers again when another admin disconnected the picked one, and asks for its readers", async () => {
    const writes = mount({
      configId: "cfg",
      landing: "ready",
      disconnectedMeanwhile: true,
    });
    const user = userEvent.setup({ delay: null });
    await user.click(await screen.findByRole("radio", { name: /\+49 30 1/ }));
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.signupConnect"],
      }),
    );
    expect(
      await screen.findByText(
        en["connectors.business.refused.selectionChanged"],
      ),
    ).toBeVisible();
    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["sharedMailboxes.readerTeam"],
      }),
      "Sales desk",
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.signupConnect"],
      }),
    );
    await waitFor(() =>
      expect(writes.map((write) => write.body)).toEqual([
        { wabaId: "w1", phoneNumberId: "p1", renewsConnectionId: "c9" },
        { wabaId: "w1", phoneNumberId: "p1", readerTeamId: team.id },
      ]),
    );
  });

  it("drops a pick the fresh list no longer lets the admin renew", async () => {
    const writes = mount({
      configId: "cfg",
      landing: "ready",
      enteredByHandMeanwhile: true,
    });
    const user = userEvent.setup({ delay: null });
    await pickNumber(user);
    const connect = screen.getByRole("button", {
      name: en["connectors.whatsapp.signupConnect"],
    });
    await user.click(connect);
    const refused = await screen.findByRole("radio", {
      name: new RegExp(en["connectors.whatsapp.signupEnteredByHand"]),
    });
    expect(refused).toBeDisabled();
    expect(refused).not.toBeChecked();
    await user.click(connect);
    for (const radio of screen.getAllByRole("radio")) {
      expect(radio).not.toBeChecked();
    }
    expect(writes).toHaveLength(1);
  });

  it("offers Connect with Meta again beside the expiry once the login it held is gone", async () => {
    mount({ configId: "cfg", landing: "ready", expired: true });
    expect(
      await screen.findByText(en["connectors.whatsapp.signupExpired"]),
    ).toBeVisible();
    expect(
      await screen.findByRole("button", {
        name: en["connectors.whatsapp.signup"],
      }),
    ).toBeVisible();
    // Nothing is left to pick, so the pick form gives way to the restart.
    expect(
      screen.queryByRole("button", {
        name: en["connectors.whatsapp.signupConnect"],
      }),
    ).not.toBeInTheDocument();
  });

  it("goes back to the way to connect when the pick is cancelled", async () => {
    mount({ configId: "cfg", landing: "ready" });
    const user = userEvent.setup({ delay: null });
    await screen.findByRole("radio", { name: /\+49 30 1/ });
    await user.click(screen.getByRole("button", { name: en["create.cancel"] }));
    expect(
      await screen.findByRole("button", {
        name: en["connectors.whatsapp.signup"],
      }),
    ).toBeVisible();
    expect(
      screen.queryByRole("radio", { name: /\+49 30 1/ }),
    ).not.toBeInTheDocument();
    // The pressed Cancel is gone, so focus stays in the steps on their title.
    expect(
      within(screen.getByRole("dialog")).getByRole("heading", {
        name: en["connectors.business.whatsapp"],
      }),
    ).toHaveFocus();
    expect(globalThis.location.hash).not.toContain("add_pick");
    expect(globalThis.location.hash).not.toContain("whatsapp_signup");
  });

  it("says inside the steps that a cancelled Meta login connected nothing", async () => {
    const writes = mount({ configId: "cfg", landing: "denied" });
    expect(
      await screen.findByText(en["connectors.whatsapp.signupDenied"]),
    ).toBeVisible();
    expect(writes).toHaveLength(0);
    // The connect step stays, so the admin can start Meta's login again.
    expect(trailState(en["addChannel.step.connect"])).toBe("current");
    expect(
      await screen.findByRole("button", {
        name: en["connectors.whatsapp.signup"],
      }),
    ).toBeVisible();
    await userEvent.setup().click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["common.close"],
      }),
    );
    await waitFor(() => {
      expect(
        screen.queryByText(en["connectors.whatsapp.signupDenied"]),
      ).toBeNull();
    });
    expect(globalThis.location.hash).not.toContain("whatsapp_signup");
  });

  // Each way the callback can stop lands on its own outcome, which names its
  // own next step. An outcome this client does not know reads as the failure.
  it.each([
    ["expired", "connectors.whatsapp.signupStateExpired"],
    ["other_browser", "connectors.whatsapp.signupOtherBrowser"],
    ["no_code", "connectors.whatsapp.signupNoCode"],
    ["no_access", "connectors.whatsapp.signupNoAccess"],
    ["read_only_seat", "connectors.whatsapp.signupReadOnlySeat"],
    ["no_app", "connectors.whatsapp.signupNoApp"],
    ["code_refused", "connectors.whatsapp.signupCodeRefused"],
    ["app_refused", "connectors.whatsapp.signupAppRefused"],
    ["meta_unreachable", "connectors.whatsapp.signupMetaUnreachable"],
    ["no_account", "connectors.whatsapp.signupNoAccount"],
    ["failed", "connectors.whatsapp.signupFailed"],
    ["a_later_outcome", "connectors.whatsapp.signupFailed"],
  ] as const)(
    "says what to do when the signup lands on %s",
    async (landing, key) => {
      const writes = mount({ configId: "cfg", landing });
      expect(await screen.findByText(en[key])).toBeVisible();
      expect(writes).toHaveLength(0);
      expect(trailState(en["addChannel.step.connect"])).toBe("current");
    },
  );

  // Meta's own screens stop these two; each message names the way past it.
  it.each([
    ["denied", "Tech Provider"],
    ["no_account", "Edit Settings"],
  ] as const)(
    "names the way past Meta's screen when the signup lands on %s",
    async (landing, step) => {
      mount({ configId: "cfg", landing });
      expect(await screen.findByText(new RegExp(step))).toBeVisible();
    },
  );
});
