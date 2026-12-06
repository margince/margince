/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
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
import type { BusinessProvider } from "./connectors.businessapi";
import {
  BusinessSetupInstructions,
  META_ACCESS_TOKEN_GUIDE,
  ZALO_API_EXPLORER,
  ZALO_SETUP_GUIDE,
} from "./connectors.businesssetup";

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
const metaNumber = {
  id: "p1",
  displayPhoneNumber: "+49 30 1",
  verifiedName: "Demo GmbH",
};
function mount(
  provider: BusinessProvider,
  options: {
    retryCount?: number;
    denied?: boolean;
    createOnly?: boolean;
    failure?: boolean;
    notConfigured?: boolean;
    accounts?: unknown[];
    teams?: (typeof team)[];
    setupRefused?: boolean;
    // The code a replacement of credentials is refused with.
    credentialsRefused?: string;
    locale?: "en" | "de";
    // The team whose seat already reads the account a connect names.
    seatTeam?: string;
  } = {},
) {
  const writes: unknown[] = [];
  const reads: string[] = [];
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
            allow: options.denied
              ? {}
              : {
                  channel_connection: options.createOnly
                    ? ["create"]
                    : ["read", "create", "update", "delete"],
                },
          }),
        );
      if (path.endsWith("/teams"))
        return json({ data: options.teams ?? [team], page: {} });
      if (path.endsWith("/verification"))
        return json({ connection: {}, verifyToken: "demo-verification-once" });
      if (path.endsWith("/phone-numbers"))
        return json({
          data: [metaNumber, { id: "p2", displayPhoneNumber: "+49 30 2" }],
        });
      if (path.endsWith("/setup"))
        return options.setupRefused
          ? json(
              {
                status: 422,
                code: "whatsapp_token_rejected",
                title: "Unprocessable",
                detail: "Meta rejected the access token.",
              },
              422,
            )
          : json({ subscribedNow: false, number: metaNumber });
      if (request.method === "GET") {
        reads.push(path);
        if (options.notConfigured)
          return json(
            {
              status: 503,
              code: "channel_credentials_not_configured",
              title: "Unavailable",
            },
            503,
          );
        return json({
          data: options.accounts ?? [],
          webhookUrl: path.endsWith("/zalo-oa")
            ? "https://crm.example/v1/channel-events/zalo-oa"
            : undefined,
        });
      }
      writes.push(
        request.method === "DELETE"
          ? { method: "DELETE", path }
          : request.body
            ? await request.json()
            : { method: request.method, path },
      );
      if (request.method === "DELETE")
        return new Response(null, { status: 204 });
      if (path.endsWith("/retry"))
        return json({ retried: options.retryCount ?? 0 });
      if (path.endsWith("/credentials") && options.credentialsRefused)
        return json(
          {
            status: 422,
            code: options.credentialsRefused,
            title: "Unprocessable",
            detail: "An English sentence from the server.",
          },
          422,
        );
      if (options.failure)
        return json({ status: 409, code: "conflict", title: "Conflict" }, 409);
      const asked = writes.at(-1) as { readerTeamId?: string };
      if (options.seatTeam && asked.readerTeamId !== options.seatTeam)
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
        provider === "whatsapp"
          ? {
              connection: {
                webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
              },
              verifyToken: "demo-verification-once",
              setup: { subscribedNow: true, number: metaNumber },
            }
          : { id: "demo-oa" },
        201,
      );
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={options.locale ?? "en"}>
        <BusinessAccountsPanel provider={provider} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return Object.assign(writes, { client, reads });
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

/** The connect form, reached as an admin reaches it: the panel's Connect
 *  opens the guided steps, and the form opens from their connect step. */
async function openConnectForm(
  user: ReturnType<typeof userEvent.setup>,
  provider: BusinessProvider,
) {
  await user.click(
    await screen.findByRole("button", {
      name: en["connectors.business.connect"],
    }),
  );
  if (provider === "whatsapp") {
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.whatsapp.manual"],
      }),
    );
  } else {
    for (let step = 0; step < 2; step++)
      await user.click(
        await screen.findByRole("button", { name: en["addChannel.next"] }),
      );
    await user.click(
      await screen.findByRole("button", { name: en["addChannel.zalo.enter"] }),
    );
  }
  await waitFor(() => expect(screen.getAllByRole("dialog")).toHaveLength(2));
  return connectForm();
}

/** The form opens over the guided steps, so it is the last dialog. */
function connectForm() {
  const dialogs = screen.getAllByRole("dialog");
  return dialogs[dialogs.length - 1];
}

async function fillAccount(
  user: ReturnType<typeof userEvent.setup>,
  provider: BusinessProvider,
) {
  await openConnectForm(user, provider);
  const fields =
    provider === "whatsapp"
      ? [
          en["connectors.business.wabaId"],
          en["connectors.business.accessToken"],
          en["connectors.business.appSecret"],
        ]
      : [
          en["connectors.business.oaId"],
          en["connectors.business.appId"],
          en["connectors.business.name"],
          en["connectors.business.accessToken"],
          en["connectors.business.refreshToken"],
          en["connectors.business.appSecret"],
          en["connectors.business.oaSecretKey"],
        ];
  for (const [index, label] of fields.entries())
    await user.type(
      screen.getByLabelText(label, { exact: false }),
      `demo-${index}`,
    );
  if (provider === "whatsapp") {
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.findNumbers"],
      }),
    );
    await user.click(await screen.findByRole("radio", { name: /\+49 30 1/ }));
  }
  await pickOption(
    user,
    screen.getByRole("combobox", { name: en["sharedMailboxes.readerTeam"] }),
    "Sales desk",
  );
}

it("keeps the callback label visible when the public address is missing", () => {
  render(
    <LocaleProvider initial="en">
      <BusinessSetupInstructions
        provider="whatsapp"
        verifyToken="demo-verification-once"
      />
    </LocaleProvider>,
  );
  expect(
    screen.getByText(en["connectors.business.callbackUrl"], { exact: true }),
  ).toBeVisible();
  expect(
    screen.getByText(en["connectors.business.publicUrlMissing"]),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", {
      name: en["connectors.business.copyCallback"],
    }),
  ).not.toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: en["connectors.business.copyVerify"] }),
  ).toBeVisible();
});

function expectMetaSetupFields(webhook: string) {
  const dialog = within(
    screen.getByRole("dialog", { name: en["connectors.business.metaTitle"] }),
  );
  const callback = dialog.getByRole("textbox", {
    name: en["connectors.business.callbackUrl"],
  });
  expect(callback).toHaveTextContent(webhook);
  const token = dialog.getByRole("textbox", {
    name: en["connectors.business.verifyToken"],
  });
  expect(token).toHaveTextContent("demo-verification-once");
  expect(
    callback.compareDocumentPosition(token) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  for (const field of ["callbackUrl", "verifyToken"] as const) {
    expect(
      dialog.getByText(en[`connectors.business.${field}`], { exact: true }),
    ).toBeVisible();
  }
  expect(
    dialog.getByRole("button", {
      name: en["connectors.business.copyCallback"],
    }),
  ).toBeVisible();
  expect(
    dialog.getByRole("button", { name: en["connectors.business.copyVerify"] }),
  ).toBeVisible();
  expect(
    dialog.getByRole("link", {
      name: `${en["connectors.business.metaDashboard"]} ${en["common.opensNewTab"]}`,
    }),
  ).toHaveAttribute("target", "_blank");
  expect(
    dialog.getByText(en["connectors.business.metaTestHelp"]),
  ).toBeVisible();
  expect(
    dialog.getAllByRole("button", { name: en["common.close"] }),
  ).toHaveLength(1);
}

function connectLabel(provider: BusinessProvider) {
  return provider === "whatsapp"
    ? en["connectors.whatsapp.verifyAndConnect"]
    : en["connectors.business.connect"];
}

describe("business account setup", () => {
  it.each<BusinessProvider>(["whatsapp", "zalo-oa"])(
    "connects %s through its API and preserves the one-time WhatsApp token",
    async (provider) => {
      const writes = mount(provider);
      const user = userEvent.setup({ delay: null });
      await fillAccount(user, provider);
      await user.click(
        within(connectForm()).getByRole("button", {
          name: connectLabel(provider),
        }),
      );
      await waitFor(() => expect(writes).toHaveLength(1));
      expect(writes[0]).toEqual(
        provider === "whatsapp"
          ? {
              readerTeamId: team.id,
              wabaId: "demo-0",
              phoneNumberId: "p1",
              displayPhoneNumber: "+49 30 1",
              accessToken: "demo-1",
              appSecret: "demo-2",
              verify: true,
            }
          : {
              readerTeamId: team.id,
              oaId: "demo-0",
              appId: "demo-1",
              displayName: "demo-2",
              accessToken: "demo-3",
              refreshToken: "demo-4",
              appSecret: "demo-5",
              oaSecretKey: "demo-6",
            },
      );
      // The steps keep the new account and go on from what the connect proved.
      if (provider === "whatsapp") {
        expect(
          await screen.findByText(
            en["connectors.whatsapp.numberVerified"].replace(
              "{number}",
              "+49 30 1",
            ),
          ),
        ).toBeVisible();
        expect(
          screen.queryByLabelText(en["connectors.business.accessToken"], {
            exact: false,
          }),
        ).not.toBeInTheDocument();
        await user.click(
          screen.getByRole("button", { name: en["addChannel.next"] }),
        );
        expect(
          await screen.findByRole("textbox", {
            name: en["connectors.business.verifyToken"],
          }),
        ).toHaveTextContent("demo-verification-once");
      } else {
        expect(
          await screen.findByText(en["addChannel.zalo.accepted"]),
        ).toBeVisible();
      }
      expect(screen.getAllByRole("dialog")).toHaveLength(1);
    },
  );
  it.each([
    [
      "whatsapp",
      [
        ["connectors.business.wabaId", "connectors.business.wabaIdHint"],
        [
          "connectors.business.accessToken",
          "connectors.business.metaAccessTokenHint",
        ],
        [
          "connectors.business.appSecret",
          "connectors.business.metaAppSecretHint",
        ],
      ],
    ],
    [
      "zalo-oa",
      [
        ["connectors.business.oaId", "connectors.business.oaIdHint"],
        ["connectors.business.appId", "connectors.business.zaloAppIdHint"],
        [
          "connectors.business.accessToken",
          "connectors.business.zaloTokenHint",
        ],
        [
          "connectors.business.refreshToken",
          "connectors.business.zaloTokenHint",
        ],
        [
          "connectors.business.appSecret",
          "connectors.business.zaloAppSecretHint",
        ],
        [
          "connectors.business.oaSecretKey",
          "connectors.business.oaSecretKeyHint",
        ],
      ],
    ],
  ] as const)(
    "says where each %s value that is easy to mix up comes from",
    async (provider, hints) => {
      mount(provider);
      const user = userEvent.setup({ delay: null });
      const dialog = within(await openConnectForm(user, provider));
      for (const [label, hint] of hints)
        expect(
          dialog.getByLabelText(en[label], { exact: false }),
        ).toHaveAccessibleDescription(en[hint]);
    },
  );
  it("opens the guided steps from the panel's Connect, at the provider's first step", async () => {
    mount("zalo-oa");
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", {
        name: en["connectors.business.connect"],
      }),
    );
    const steps = within(await screen.findByRole("dialog"));
    expect(
      steps.getByRole("heading", { name: en["connectors.business.zalo"] }),
    ).toBeVisible();
    expect(
      steps.getByRole("link", {
        name: new RegExp(en["addChannel.zalo.guideLink"]),
      }),
    ).toHaveAttribute("href", ZALO_SETUP_GUIDE);
    expect(
      steps.getByRole("link", {
        name: new RegExp(en["addChannel.zalo.explorerLink"]),
      }),
    ).toHaveAttribute("href", ZALO_API_EXPLORER);
    expect(
      await steps.findByRole("textbox", { name: en["addChannel.zalo.domain"] }),
    ).toHaveTextContent("crm.example");
  });

  it("links Meta's token guide from the WhatsApp connect form", async () => {
    mount("whatsapp");
    const user = userEvent.setup({ delay: null });
    const dialog = within(await openConnectForm(user, "whatsapp"));
    expect(
      dialog.getByRole("link", {
        name: new RegExp(en["connectors.business.metaTokenGuide"]),
      }),
    ).toHaveAttribute("href", META_ACCESS_TOKEN_GUIDE);
  });

  it("names the team that already reads a reconnected account and connects with it", async () => {
    const support = {
      id: "018f3a1b-0000-7000-8000-0000000000e2",
      name: "Support",
    };
    const writes = mount("zalo-oa", {
      teams: [team, support],
      seatTeam: support.id,
    });
    const user = userEvent.setup({ delay: null });
    await fillAccount(user, "zalo-oa");
    const dialog = connectForm();
    const connect = within(dialog).getByRole("button", {
      name: connectLabel("zalo-oa"),
    });
    await user.click(connect);
    expect(
      await within(dialog).findByText(
        /^Support already reads this account, so the team is set back to it/,
      ),
    ).toBeVisible();
    expect(
      within(dialog).getByRole("combobox", {
        name: en["sharedMailboxes.readerTeam"],
      }),
    ).toHaveTextContent("Support");

    await user.click(connect);
    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[1]).toMatchObject({
      readerTeamId: support.id,
      oaId: "demo-0",
    });
    expect(
      await screen.findByText(en["addChannel.zalo.accepted"]),
    ).toBeVisible();
  });
  it("keeps credentials in the form when connecting is refused", async () => {
    const writes = mount("whatsapp", { failure: true });
    const user = userEvent.setup({ delay: null });
    await fillAccount(user, "whatsapp");
    await user.click(
      within(connectForm()).getByRole("button", {
        name: connectLabel("whatsapp"),
      }),
    );
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(
      screen.getByLabelText(en["connectors.business.accessToken"], {
        exact: false,
      }),
    ).toHaveValue("demo-1");
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });
  it.each(["none", "create only"])(
    "hides setup with %s grants after the session has loaded",
    async (grants) => {
      const writes = mount("whatsapp");
      expect(
        await screen.findByRole("button", {
          name: en["connectors.business.connect"],
        }),
      ).toBeInTheDocument();
      await act(async () => {
        writes.client.setQueryData(
          ["me"],
          meFixture({
            allow: grants === "none" ? {} : { channel_connection: ["create"] },
          }),
        );
      });
      await waitFor(() =>
        expect(
          screen.queryByRole("button", {
            name: en["connectors.business.connect"],
          }),
        ).not.toBeInTheDocument(),
      );
    },
  );
  it("explains missing credentials without offering a connect that must fail", async () => {
    mount("whatsapp", { notConfigured: true });
    expect(
      await screen.findByText(en["connectors.telegramNotConfiguredTitle"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: en["connectors.business.connect"] }),
    ).not.toBeInTheDocument();
  });
  it("withholds reader controls for an account status from a newer server", async () => {
    mount("whatsapp", {
      accounts: [
        {
          id: "wa-future",
          displayPhoneNumber: "+49 170 1234567",
          status: "awaiting_review",
          readerTeamId: team.id,
          mailVisibility: "held",
        },
      ],
    });
    expect(
      await screen.findByText(en["connectors.business.attention"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: en["connectors.tgbiz.changeReaders"],
      }),
    ).not.toBeInTheDocument();
  });
  it("changes readers through the provider's visibility route", async () => {
    const writes = mount("whatsapp", {
      accounts: [
        {
          id: "wa-demo",
          displayPhoneNumber: "+49 170 1234567",
          status: "connected",
          readerTeamId: team.id,
          mailVisibility: "held",
        },
      ],
    });
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", {
        name: en["connectors.tgbiz.changeReaders"],
      }),
    );
    await user.click(screen.getByRole("radio", { name: /Shared/ }));
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.tgbiz.visibilityConfirm"],
      }),
    );
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]).toEqual({
      mail_visibility: "shared",
      confirm: true,
    });
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });
  it("asks explicitly before disconnecting an account whose access expired", async () => {
    const writes = mount("zalo-oa", {
      accounts: [
        {
          id: "oa-demo",
          displayName: "Customer desk",
          status: "reauth_required",
          readerTeamId: team.id,
          mailVisibility: "shared",
        },
      ],
    });
    const user = userEvent.setup({ delay: null });
    expect(
      await screen.findByText(en["connectors.business.attention"]),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", {
        name: /Actions.*Customer desk|Customer desk.*actions/i,
      }),
    );
    await user.click(
      screen.getByRole("button", { name: en["connectors.disconnect"] }),
    );
    expect(screen.getByRole("dialog")).toHaveTextContent(
      en["connectors.business.disconnectHelp"],
    );
    expect(writes).toHaveLength(0);
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["connectors.disconnect"],
      }),
    );
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0]).toEqual({
      method: "DELETE",
      path: expect.stringMatching(/channel-connections\/zalo-oa\/oa-demo$/),
    });
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });
});

it("puts Replace credentials first on a number whose deliveries are refused", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "wa-demo",
        displayPhoneNumber: "+49 30 2",
        wabaId: "demo-waba",
        phoneNumberId: "demo-number",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "shared",
        refusedDeliveries: 12,
        refusedSince: "2026-11-02T09:00:00Z",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  expect(
    await screen.findByText(en["connectors.business.refused"]),
  ).toBeInTheDocument();
  expect(
    screen.getByText(/12 deliveries naming this number were refused/),
  ).toBeVisible();
  await user.click(
    screen.getByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    }),
  );
  const dialog = within(screen.getByRole("dialog"));
  expect(
    dialog.getByLabelText(en["connectors.business.appSecret"], {
      exact: false,
    }),
  ).toHaveAccessibleDescription(en["connectors.business.metaAppSecretHint"]);
  expect(
    dialog.getByText(en["connectors.business.replaceHelpWhatsApp"]),
  ).toBeVisible();
});

it("keeps Change readers in the menu of a number whose deliveries are refused", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "wa-demo",
        displayPhoneNumber: "+49 30 2",
        wabaId: "demo-waba",
        phoneNumberId: "demo-number",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "shared",
        refusedDeliveries: 3,
        refusedSince: "2026-11-02T09:00:00Z",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await screen.findByText(en["connectors.business.refused"]);
  await user.click(
    screen.getByRole("button", {
      name: /Actions.*\+49 30 2|\+49 30 2.*actions/i,
    }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.tgbiz.changeReaders"] }),
  );
  expect(screen.getByRole("dialog")).toBeInTheDocument();
  expect(
    screen.getAllByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    }),
  ).toHaveLength(1);
});

it("can retrieve the webhook token again from an existing account's setup guide", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "existing",
        displayPhoneNumber: "+49 170 1234567",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "held",
        webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.business.setup"] }),
  );
  expect(
    screen.getByRole("textbox", {
      name: en["connectors.business.callbackUrl"],
    }),
  ).toHaveTextContent("https://crm.example/v1/channel-events/whatsapp");
  expect(
    screen.getByText(en["connectors.business.verifyToken"], { exact: true }),
  ).toBeVisible();
  expect(
    screen.queryByRole("textbox", {
      name: en["connectors.business.verifyToken"],
    }),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", {
      name: en["connectors.business.showVerifyToken"],
    }),
  );
  expect(
    await screen.findByRole("textbox", {
      name: en["connectors.business.verifyToken"],
    }),
  ).toHaveTextContent("demo-verification-once");
  expectMetaSetupFields("https://crm.example/v1/channel-events/whatsapp");
  await user.click(screen.getByText(en["connectors.business.metaAdmin"]));
  expect(
    screen.getByRole("link", {
      name: `${en["connectors.business.metaAccountDocs"]} ${en["common.opensNewTab"]}`,
    }),
  ).toBeVisible();
});

it("sends a newly chosen reader team without changing the account's visibility", async () => {
  const nextTeam = {
    id: "018f3a1b-0000-7000-8000-0000000000e2",
    name: "Customer care",
  };
  const writes = mount("whatsapp", {
    teams: [team, nextTeam],
    accounts: [
      {
        id: "wa-demo",
        displayPhoneNumber: "+49 170 1234567",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "held",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", {
      name: en["connectors.tgbiz.changeReaders"],
    }),
  );
  await pickOption(
    user,
    screen.getByRole("combobox", {
      name: new RegExp(en["sharedMailboxes.readerTeam"]),
    }),
    nextTeam.name,
  );
  await user.click(
    screen.getByRole("button", {
      name: en["connectors.tgbiz.visibilityConfirm"],
    }),
  );
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toEqual({
    mail_visibility: "held",
    confirm: true,
    readerTeamId: nextTeam.id,
  });
});

it.each([
  { count: 1, message: /^Queued 1 retained event for another attempt\./ },
  { count: 2, message: /^Queued 2 retained events for another attempt\./ },
])(
  "uses the right word for $count queued business events",
  async ({ count, message }) => {
    mount("whatsapp", {
      retryCount: count,
      accounts: [
        {
          id: "wa-demo",
          displayPhoneNumber: "+49 170 1234567",
          status: "connected",
          readerTeamId: team.id,
          mailVisibility: "held",
        },
      ],
    });
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", {
        name: "Actions for +49 170 1234567",
      }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.business.retryEvents"],
      }),
    );
    expect(await screen.findByText(message)).toBeVisible();
  },
);

describe("checking a connected WhatsApp number", () => {
  const live = {
    id: "wa-live",
    wabaId: "w1",
    phoneNumberId: "p1",
    displayPhoneNumber: "+49 30 1",
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  async function openCheck(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", { name: "Actions for +49 30 1" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.checkSetup"],
      }),
    );
  }

  it("shows what Meta confirmed, without writing to the connection", async () => {
    const writes = mount("whatsapp", { accounts: [live] });
    const user = userEvent.setup({ delay: null });
    await openCheck(user);
    expect(
      await screen.findByText(en["connectors.whatsapp.subscribedAlready"]),
    ).toBeVisible();
    expect(writes).toHaveLength(0);
  });

  it("shows Meta's refusal and offers the check again", async () => {
    mount("whatsapp", { accounts: [live], setupRefused: true });
    const user = userEvent.setup({ delay: null });
    await openCheck(user);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      en["connectors.business.refused.tokenRejected"],
    );
    expect(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.checkAgain"],
      }),
    ).toBeEnabled();
  });
});

describe("replacing the credentials of a Zalo Official Account", () => {
  const oa = {
    id: "oa-live",
    oaId: "2958193800373016066",
    appId: "app-1",
    displayName: "Shop",
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  async function replace(
    user: ReturnType<typeof userEvent.setup>,
    actions: string,
    labels: Record<string, string>,
  ) {
    await user.click(await screen.findByRole("button", { name: actions }));
    await user.click(
      screen.getByRole("button", { name: labels.replaceCredentials }),
    );
    const dialog = screen.getByRole("dialog");
    for (const field of [
      labels.accessToken,
      labels.refreshToken,
      labels.appSecret,
      labels.oaSecretKey,
    ])
      await user.type(
        within(dialog).getByLabelText(field, { exact: false }),
        "pasted",
      );
    await user.click(
      within(dialog).getByRole("button", { name: labels.replaceCredentials }),
    );
  }

  it("names the secret each field takes and promises no verification token", async () => {
    mount("zalo-oa", { accounts: [oa] });
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", { name: "Actions for Shop" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.business.replaceCredentials"],
      }),
    );
    const dialog = within(screen.getByRole("dialog"));
    expect(
      dialog.getByText(en["connectors.business.replaceHelpZalo"]),
    ).toBeVisible();
    expect(dialog.queryByText(/verification token/)).toBeNull();
    for (const [label, hint] of [
      [
        "connectors.business.appSecret",
        "connectors.business.zaloAppSecretHint",
      ],
      [
        "connectors.business.oaSecretKey",
        "connectors.business.oaSecretKeyHint",
      ],
    ] as const) {
      expect(
        dialog.getByLabelText(en[label], { exact: false }),
      ).toHaveAccessibleDescription(en[hint]);
    }
  });

  it("says the tokens belong to another Official Account, in the reader's language", async () => {
    const { de } = await import("../../i18n/de");
    const writes = mount("zalo-oa", {
      accounts: [oa],
      credentialsRefused: "zalo_oa_mismatch",
      locale: "de",
    });
    const user = userEvent.setup({ delay: null });
    await replace(user, "Aktionen für Shop", {
      replaceCredentials: de["connectors.business.replaceCredentials"],
      accessToken: de["connectors.business.accessToken"],
      refreshToken: de["connectors.business.refreshToken"],
      appSecret: de["connectors.business.appSecret"],
      oaSecretKey: de["connectors.business.oaSecretKey"],
    });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      de["connectors.business.refused.zaloOAMismatch"],
    );
    expect(writes).toHaveLength(1);
    expect(screen.getByRole("dialog")).toBeVisible();
  });
});
