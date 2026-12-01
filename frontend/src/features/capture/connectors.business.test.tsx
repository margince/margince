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
import { BusinessSetupInstructions } from "./connectors.businesssetup";

const team = { id: "018f3a1b-0000-7000-8000-0000000000e1", name: "Sales desk" };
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
        return json({ data: options.accounts ?? [] });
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
      if (options.failure)
        return json({ status: 409, code: "conflict", title: "Conflict" }, 409);
      return json(
        provider === "whatsapp"
          ? {
              connection: {
                webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
              },
              verifyToken: "demo-verification-once",
            }
          : { id: "demo-oa" },
        201,
      );
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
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

async function fillAccount(
  user: ReturnType<typeof userEvent.setup>,
  provider: BusinessProvider,
) {
  await user.click(
    await screen.findByRole("button", {
      name: en["connectors.business.connect"],
    }),
  );
  const fields =
    provider === "whatsapp"
      ? [
          en["connectors.business.wabaId"],
          en["connectors.business.phoneNumberId"],
          en["connectors.business.phone"],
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

describe("business account setup", () => {
  it.each<BusinessProvider>(["whatsapp", "zalo-oa"])(
    "connects %s through its API and preserves the one-time WhatsApp token",
    async (provider) => {
      const writes = mount(provider);
      const user = userEvent.setup({ delay: null });
      await fillAccount(user, provider);
      await user.click(
        within(screen.getByRole("dialog")).getByRole("button", {
          name: en["connectors.business.connect"],
        }),
      );
      await waitFor(() => expect(writes).toHaveLength(1));
      expect(writes[0]).toEqual(
        provider === "whatsapp"
          ? {
              readerTeamId: team.id,
              wabaId: "demo-0",
              phoneNumberId: "demo-1",
              displayPhoneNumber: "demo-2",
              accessToken: "demo-3",
              appSecret: "demo-4",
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
      if (provider === "whatsapp") {
        expect(
          await screen.findByRole("textbox", {
            name: en["connectors.business.verifyToken"],
          }),
        ).toHaveTextContent("demo-verification-once");
        expectMetaSetupFields("https://crm.example/v1/channel-events/whatsapp");
        expect(
          screen.queryByLabelText(en["connectors.business.accessToken"], {
            exact: false,
          }),
        ).not.toBeInTheDocument();
      } else {
        expect(
          screen.getByText(en["connectors.business.zaloSetup"]),
        ).toBeVisible();
        expect(
          screen.queryByRole("link", {
            name: `${en["connectors.business.metaDashboard"]} ${en["common.opensNewTab"]}`,
          }),
        ).not.toBeInTheDocument();
        expect(
          screen.queryByText(en["connectors.business.verifyToken"]),
        ).not.toBeInTheDocument();
      }
      await user.click(
        screen.getByRole("button", { name: en["common.close"] }),
      );
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );
    },
  );
  it("keeps credentials in the form when connecting is refused", async () => {
    const writes = mount("whatsapp", { failure: true });
    const user = userEvent.setup({ delay: null });
    await fillAccount(user, "whatsapp");
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["connectors.business.connect"],
      }),
    );
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(
      screen.getByLabelText(en["connectors.business.accessToken"], {
        exact: false,
      }),
    ).toHaveValue("demo-3");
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
