/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import type userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { stubClipboard } from "../../design-system/clipboard-testing";
import { pickOption } from "../../design-system/select-testing";
import { en, type MessageKey } from "../../i18n/en";
import {
  button,
  copy,
  fakeServer,
  findButton,
  metaNumber,
  mountDialog,
  nextButton,
  team,
  updateAccount,
  WEBHOOK,
  ZALO_OA_NAME,
} from "./connectors.addchannel.testkit";
import { businessTitles } from "./connectors.businessapi";
import {
  ZALO_API_EXPLORER,
  ZALO_SETUP_GUIDE,
} from "./connectors.businesssetup";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type User = ReturnType<typeof userEvent.setup>;

const WHATSAPP_FIELDS: readonly MessageKey[] = [
  "connectors.business.wabaId",
  "connectors.business.accessToken",
  "connectors.business.appSecret",
];

const ZALO_FIELDS: readonly MessageKey[] = [
  "connectors.business.oaId",
  "connectors.business.appId",
  "connectors.business.name",
  "connectors.business.accessToken",
  "connectors.business.refreshToken",
  "connectors.business.appSecret",
  "connectors.business.oaSecretKey",
];

/** Fills the provider's existing connect dialog and submits it. */
async function connectInDialog(
  user: User,
  fields: readonly MessageKey[],
  confirm: MessageKey,
) {
  const provider = fields === WHATSAPP_FIELDS ? "whatsapp" : "zalo-oa";
  // The flow's own dialog carries the provider's name too; the connect
  // dialog is stacked on top of it.
  const named = await screen.findAllByRole("dialog", {
    name: en[businessTitles[provider]],
  });
  const dialog = within(named[named.length - 1]);
  for (const [index, label] of fields.entries()) {
    await user.type(
      dialog.getByLabelText(en[label], { exact: false }),
      `demo-${index}`,
    );
  }
  if (fields === WHATSAPP_FIELDS) {
    await user.click(
      dialog.getByRole("button", {
        name: en["connectors.whatsapp.findNumbers"],
      }),
    );
    await user.click(await screen.findByRole("radio", { name: /\+49 30 1/ }));
  }
  await pickOption(
    user,
    dialog.getByRole("combobox", { name: en["sharedMailboxes.readerTeam"] }),
    team.name,
  );
  await user.click(dialog.getByRole("button", { name: en[confirm] }));
}

async function connectWhatsApp(server: ReturnType<typeof fakeServer>) {
  const mounted = mountDialog(server, "whatsapp");
  await mounted.user.click(await findButton("addChannel.whatsapp.manual"));
  await connectInDialog(
    mounted.user,
    WHATSAPP_FIELDS,
    "connectors.whatsapp.verifyAndConnect",
  );
  await screen.findByText(en["connectors.whatsapp.checkAgain"]);
  return mounted;
}

describe("connecting a WhatsApp number", () => {
  it("offers Connect with Meta once the Meta app is set up", async () => {
    mountDialog(
      fakeServer({ meta: { configured: true, config_id: "cfg-1" } }),
      "whatsapp",
    );
    expect(
      await screen.findByText(en["addChannel.whatsapp.metaHelp"]),
    ).toBeVisible();
    expect(button("connectors.whatsapp.signup")).toBeVisible();
    expect(button("addChannel.whatsapp.manual")).toBeVisible();
  });

  it("falls back to manual entry without a Meta app", async () => {
    mountDialog(fakeServer(), "whatsapp");
    expect(
      await screen.findByText(en["addChannel.whatsapp.metaMissing"]),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["connectors.whatsapp.signup"] }),
    ).not.toBeInTheDocument();
    expect(nextButton()).toBeDisabled();
    expect(
      screen.getByText(en["addChannel.whatsapp.connectFirst"]),
    ).toBeInTheDocument();
  });

  it("shows what Meta confirmed and checks it again on request", async () => {
    const server = fakeServer();
    const { user } = await connectWhatsApp(server);
    const confirmed = screen.getByRole("list", {
      name: en["addChannel.whatsapp.checkLabel"],
    });
    expect(
      within(confirmed)
        .getAllByRole("listitem")
        .map((line) => line.textContent),
    ).toEqual([
      expect.stringContaining(
        copy("connectors.whatsapp.numberVerified", {
          number: metaNumber.displayPhoneNumber,
        }),
      ),
      expect.stringContaining(en["connectors.whatsapp.subscribedNow"]),
      expect.stringContaining(en["connectors.whatsapp.pairMatched"]),
    ]);
    expect(nextButton()).toBeEnabled();
    await user.click(button("connectors.whatsapp.checkAgain"));
    await waitFor(() =>
      expect(server.writes).toContain(
        "POST /channel-connections/whatsapp/wa-new/setup",
      ),
    );
    expect(
      await within(confirmed).findByText(
        en["connectors.whatsapp.subscribedAlready"],
      ),
    ).toBeVisible();
    expect(nextButton()).toBeEnabled();
  });

  it("holds the way on when the check again is refused", async () => {
    const server = fakeServer({ whatsappSetup: 502 });
    const { user } = await connectWhatsApp(server);
    expect(nextButton()).toBeEnabled();
    await user.click(button("connectors.whatsapp.checkAgain"));
    expect(
      await screen.findByText(en["channelLink.refused.providerUnreachable"]),
    ).toBeVisible();
    expect(nextButton()).toBeDisabled();
    expect(screen.getByText(en["addChannel.fixFirst"])).toBeInTheDocument();
  });

  it("gives the webhook values, then waits for the test message", async () => {
    const server = fakeServer();
    const { user, poll, onClose } = await connectWhatsApp(server);
    await user.click(nextButton());
    expect(
      await screen.findByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
      }),
    ).toHaveTextContent(`${WEBHOOK}/whatsapp`);
    expect(
      screen.getByRole("textbox", {
        name: en["connectors.business.verifyToken"],
      }),
    ).toHaveTextContent("demo-verification-once");
    await user.click(nextButton());
    expect(
      await screen.findByText(
        copy("addChannel.whatsapp.send", {
          number: metaNumber.displayPhoneNumber,
        }),
      ),
    ).toBeVisible();
    expect(nextButton()).toBeDisabled();
    updateAccount(server, "whatsapp", {
      lastReceivedAt: "2026-03-04T09:30:00Z",
      lastProcessedAt: "2026-03-04T09:30:05Z",
    });
    await poll();
    expect(await screen.findByText(/^Received .* and filed$/)).toBeVisible();
    await user.click(nextButton());
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("says why a test message was not filed", async () => {
    const server = fakeServer();
    const { user, poll } = await connectWhatsApp(server);
    await user.click(nextButton());
    await user.click(await findButton("addChannel.next"));
    await screen.findByText(en["addChannel.listening"]);
    updateAccount(server, "whatsapp", {
      lastReceivedAt: "2026-03-04T09:30:00Z",
      lastErrorClass: "provider_error",
    });
    await poll();
    expect(await screen.findByText(/^Received .*, not filed$/)).toBeVisible();
    expect(
      screen.getByText(en["connectors.business.processingError"], {
        exact: false,
      }),
    ).toBeVisible();
  });
});

describe("connecting a Zalo OA", () => {
  it("walks Zalo's order: app and domain, webhook and key, values, test", async () => {
    const server = fakeServer();
    const { user, poll } = mountDialog(server, "zalo");
    const clipboard = stubClipboard("accepts");
    const guide = await screen.findByRole("link", {
      name: new RegExp(en["addChannel.zalo.guideLink"]),
    });
    expect(guide).toHaveAttribute("href", ZALO_SETUP_GUIDE);
    const app = guide.closest("ol, ul");
    expect(
      [...(app?.querySelectorAll(":scope > li") ?? [])].map(
        (step) => step.textContent,
      ),
    ).toEqual([
      expect.stringContaining(en["addChannel.zalo.consoleCreate"]),
      expect.stringContaining(en["addChannel.zalo.consoleDomain"]),
      expect.stringContaining(en["addChannel.zalo.consoleTokens"]),
      expect.stringContaining(en["addChannel.zalo.consoleKeep"]),
    ]);
    expect(
      await screen.findByRole("textbox", {
        name: en["addChannel.zalo.domain"],
      }),
    ).toHaveTextContent(/^crm\.example$/);
    expect(
      screen.getByRole("link", {
        name: new RegExp(en["addChannel.zalo.explorerLink"]),
      }),
    ).toHaveAttribute("href", ZALO_API_EXPLORER);
    await user.click(button("addChannel.zalo.copyDomain"));
    expect(clipboard.written).toEqual(["crm.example"]);

    await user.click(nextButton());
    expect(
      await screen.findByText(en["addChannel.zalo.secretKeyHelp"]),
    ).toBeVisible();
    expect(
      screen.getByRole("textbox", {
        name: en["connectors.business.webhookUrl"],
      }),
    ).toHaveTextContent(`${WEBHOOK}/zalo`);
    await user.click(button("connectors.business.copyWebhook"));
    expect(
      await screen.findByRole("button", {
        name: copy("connectors.business.copiedField", {
          field: en["connectors.business.webhookUrl"],
        }),
      }),
    ).toBeVisible();
    expect(clipboard.written).toEqual(["crm.example", `${WEBHOOK}/zalo`]);

    await user.click(nextButton());
    expect(nextButton()).toBeDisabled();
    await user.click(await findButton("addChannel.zalo.enter"));
    expect(
      screen.queryByText(en["connectors.business.zaloFirstTitle"]),
    ).not.toBeInTheDocument();
    await connectInDialog(user, ZALO_FIELDS, "connectors.business.connect");
    const checked = await screen.findByRole("list", {
      name: en["addChannel.step.connect"],
    });
    expect(within(checked).getAllByRole("listitem")).toHaveLength(2);
    expect(
      within(checked).getByText(en["addChannel.zalo.accepted"]),
    ).toBeVisible();
    expect(
      within(checked).getByText(
        copy("addChannel.zalo.account", { name: ZALO_OA_NAME }),
      ),
    ).toBeVisible();

    await user.click(nextButton());
    expect(
      await screen.findByText(
        copy("addChannel.zalo.send", { name: "Demo OA" }),
      ),
    ).toBeVisible();
    updateAccount(server, "zalo", { lastReceivedAt: "2026-03-04T09:30:00Z" });
    await poll();
    expect(await screen.findByText(en["addChannel.filing"])).toBeVisible();
    expect(server.writes).toEqual(["POST /channel-connections/zalo-oa"]);
  });

  it("asks the operator for the public address when the API has none", async () => {
    mountDialog(fakeServer({ zaloWebhook: null }), "zalo");
    expect(
      await screen.findByText(en["connectors.business.publicUrlMissing"]),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["addChannel.zalo.copyDomain"] }),
    ).not.toBeInTheDocument();
  });

  it("names the OA by its id when Zalo answers no name", async () => {
    const { user } = mountDialog(fakeServer({ zaloOAName: undefined }), "zalo");
    await user.click(await findButton("addChannel.next"));
    await user.click(await findButton("addChannel.next"));
    await user.click(await findButton("addChannel.zalo.enter"));
    await connectInDialog(user, ZALO_FIELDS, "connectors.business.connect");
    expect(
      await screen.findByText(
        // The id the admin typed, which the connect answers back.
        copy("addChannel.zalo.account", { name: "demo-0" }),
      ),
    ).toBeVisible();
  });
});
