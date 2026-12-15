/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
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
import { mount, team } from "./connectors.business.testkit";
import type { BusinessProvider } from "./connectors.businessapi";
import {
  BusinessSetupInstructions,
  PROVIDER_LINKS,
} from "./connectors.businesssetup";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

/** The name of the row a provider's card shows before its first account. */
function setUpName(provider: BusinessProvider) {
  return en["connectors.channel.setUpLabel"].replace(
    "{channel}",
    en[
      provider === "whatsapp"
        ? "connectors.channel.whatsappNumber"
        : "connectors.channel.zaloName"
    ],
  );
}

/** The connect form, reached as an admin reaches it: the card's Set up opens
 *  the guided steps, and the form opens from their connect step. */
async function openConnectForm(
  user: ReturnType<typeof userEvent.setup>,
  provider: BusinessProvider,
) {
  await user.click(
    await screen.findByRole("button", { name: setUpName(provider) }),
  );
  // The steps open with the card's click, so each button is there at once.
  if (provider === "whatsapp") {
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.whatsapp.manual"],
      }),
    );
  } else {
    for (let step = 0; step < 2; step++)
      await user.click(
        screen.getByRole("button", { name: en["addChannel.next"] }),
      );
    await user.click(
      screen.getByRole("button", { name: en["addChannel.zalo.enter"] }),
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
          "connectors.business.zaloRefreshTokenHint",
        ],
        ["connectors.business.name", "connectors.business.nameHint"],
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
  it("offers an empty card's first account as a Set up row", async () => {
    mount("whatsapp");
    expect(
      await screen.findByRole("heading", {
        name: en["connectors.channel.whatsappNumber"],
      }),
    ).toBeVisible();
    expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    expect(
      screen.getByText(en["connectors.channel.whatsappFact"]),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["connectors.business.connect"] }),
    ).not.toBeInTheDocument();
  });

  it("opens the guided steps from the card's Set up, at the provider's first step", async () => {
    mount("zalo-oa");
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", { name: setUpName("zalo-oa") }),
    );
    const steps = within(await screen.findByRole("dialog"));
    expect(
      steps.getByRole("heading", { name: en["connectors.business.zalo"] }),
    ).toBeVisible();
    expect(
      steps.getByRole("link", {
        name: new RegExp(en["addChannel.zalo.consoleLink"]),
      }),
    ).toHaveAttribute("href", PROVIDER_LINKS.zaloConsole);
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
    ).toHaveAttribute("href", PROVIDER_LINKS.metaTokenGuide);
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
  it.each([
    ["none", [], true],
    ["create only", ["create"], true],
    ["update without create", ["read", "update"], false],
  ] as const)(
    "hides setup with %s grants after the session has loaded",
    async (_, grants, withheld) => {
      const writes = mount("whatsapp");
      expect(
        await screen.findByRole("button", { name: setUpName("whatsapp") }),
      ).toBeInTheDocument();
      await act(async () => {
        writes.client.setQueryData(
          ["me"],
          meFixture({ allow: { channel_connection: [...grants] } }),
        );
      });
      await waitFor(() =>
        expect(
          screen.queryByRole("button", { name: setUpName("whatsapp") }),
        ).not.toBeInTheDocument(),
      );
      // A reader who may change accounts still sees the empty row.
      if (withheld)
        expect(
          screen.getByText(en["connectors.channel.withheld"]),
        ).toBeVisible();
      else
        expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    },
  );
  it("keeps the rows with a gate of their own in a withheld card", async () => {
    mount("whatsapp", { grants: ["read"], children: <p>Meta app</p> });
    expect(
      await screen.findByText(en["connectors.channel.withheld"]),
    ).toBeVisible();
    expect(screen.getByText("Meta app")).toBeVisible();
  });
  it("says the installation does not serve the channel, without a Set up that must fail", async () => {
    mount("whatsapp", { notConfigured: true });
    expect(
      await screen.findByText(en["connectors.channel.unavailable"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["connectors.channel.unavailableReason"]),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: setUpName("whatsapp") }),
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
    const user = userEvent.setup({ delay: null });
    expect(
      await screen.findByText(en["connectors.business.attention"]),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Actions for +49 170 1234567" }),
    );
    expect(
      screen.getByRole("button", { name: en["connectors.business.setup"] }),
    ).toBeVisible();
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
        name: "Actions for +49 170 1234567",
      }),
    );
    await user.click(
      screen.getByRole("button", {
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
  it("keeps a reader change the server confirmed through a failed refresh", async () => {
    const options = {
      listRefused: false,
      accounts: [
        {
          id: "wa-demo",
          displayPhoneNumber: "+49 170 1234567",
          status: "connected",
          readerTeamId: team.id,
          mailVisibility: "held",
        },
      ],
    };
    mount("whatsapp", options);
    const user = userEvent.setup({ delay: null });
    await screen.findByText(/Read by Sales desk · Held/);
    options.listRefused = true;
    await user.click(
      screen.getByRole("button", { name: "Actions for +49 170 1234567" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.tgbiz.changeReaders"],
      }),
    );
    await user.click(screen.getByRole("radio", { name: /Shared/ }));
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.tgbiz.visibilityConfirm"],
      }),
    );
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(screen.getByText(/Read by Sales desk · Shared/)).toBeVisible();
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

it("opens the guided steps at an existing number's connect step and asks Meta again", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "existing",
        displayPhoneNumber: "+49 170 1234567",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "held",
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
  expect(await screen.findByRole("dialog")).toBeInTheDocument();
  expect(globalThis.location.hash).toContain("add_step=connect");
  expect(globalThis.location.hash).toContain("add_account=existing");
  expect(globalThis.location.hash).toContain("add_guide=1");
  expect(
    await screen.findByRole("list", {
      name: en["addChannel.whatsapp.checkLabel"],
    }),
  ).toBeVisible();
  globalThis.history.replaceState(null, "", "/");
});

it("opens an OA's setup guide on its connect step and asks Zalo again", async () => {
  mount("zalo-oa", {
    accounts: [
      {
        id: "oa-existing",
        oaId: "9990001",
        appId: "1",
        displayName: "Demo OA",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "held",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for Demo OA" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.business.setup"] }),
  );
  expect(
    await screen.findByText(
      new RegExp(
        `${en["connectors.zalo.check.renewed"]}|${en["connectors.zalo.check.fresh"]}`,
      ),
    ),
  ).toBeVisible();
  expect(globalThis.location.hash).toContain("add_step=connect");
  await user.click(
    within(screen.getByRole("dialog")).getByRole("button", {
      name: en["common.close"],
    }),
  );
  expect(globalThis.location.hash).not.toContain("add_account");
  globalThis.history.replaceState(null, "", "/");
});

// The guided steps take saved credentials as checked, which a refused account
// has not passed.
it("shows the plain setup guide for an account whose credentials were refused", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "refused",
        displayPhoneNumber: "+49 170 1234567",
        status: "reauth_required",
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
  expect(await screen.findByRole("dialog")).toBeInTheDocument();
  expect(globalThis.location.hash).not.toContain("add_step");
});

// A panel has one primary: the first refused account's fix. The next refused
// account offers the same verb without the fill.
it("fills only the first refused account's Replace credentials", async () => {
  const refused = {
    status: "reauth_required",
    readerTeamId: team.id,
    mailVisibility: "held",
    webhookUrl: "https://crm.example/v1/channel-events/whatsapp",
  };
  mount("whatsapp", {
    accounts: [
      { ...refused, id: "first", displayPhoneNumber: "+49 170 1234567" },
      { ...refused, id: "second", displayPhoneNumber: "+49 170 7654321" },
    ],
  });
  const fixes = await screen.findAllByRole("button", {
    name: en["connectors.business.replaceCredentials"],
  });
  expect(fixes.map((fix) => fix.classList.contains("btn-primary"))).toEqual([
    true,
    false,
  ]);
});

// A reader who may not connect cannot open the guided steps, so the setup
// guide shows the values to copy.
it("can retrieve the webhook token again from an existing account's setup guide", async () => {
  mount("whatsapp", {
    grants: ["read", "update"],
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
