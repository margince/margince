/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import type { QueryClient } from "@tanstack/react-query";

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { en } from "../../i18n/en";
import { AddCustomerChannel } from "./connectors.addchannel";
import {
  bot,
  button,
  fakeServer,
  findButton,
  mountDialog,
  mountWith,
  nextButton,
} from "./connectors.addchannel.testkit";
import { businessAccountsKey } from "./connectors.businessapi";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Add customer channel entry", () => {
  it("is offered to a reader who may connect and check accounts", async () => {
    const { user } = mountWith(fakeServer(), <AddCustomerChannel />);
    await user.click(await findButton("addChannel.open"));
    expect(
      await screen.findByRole("dialog", { name: en["addChannel.title"] }),
    ).toBeVisible();
  });

  it.each([
    ["only reads accounts", { channel_connection: ["read"] }],
    ["connects without checking", { channel_connection: ["read", "create"] }],
  ] as const)("is withheld from a reader who %s", async (_, grants) => {
    const { client } = mountWith(
      fakeServer({
        grants: { channel_connection: [...grants.channel_connection] },
      }),
      <AddCustomerChannel />,
    );
    await waitFor(() =>
      expect(client.getQueryState(["me"])?.status).toBe("success"),
    );
    expect(
      screen.queryByRole("button", { name: en["addChannel.open"] }),
    ).not.toBeInTheDocument();
  });
});

describe("the weight of the Add customer channel entry", () => {
  /** Waits until every list the entry reads has answered. */
  async function settled(client: QueryClient) {
    await waitFor(() => {
      for (const key of [
        ["me"],
        ["channel-connections"],
        businessAccountsKey("whatsapp"),
        businessAccountsKey("zalo-oa"),
      ]) {
        expect(client.getQueryState(key)?.status).toBe("success");
      }
    });
  }

  it("is the page's primary button while no customer channel exists", async () => {
    const { client } = mountWith(fakeServer(), <AddCustomerChannel />);
    await settled(client);
    expect(button("addChannel.open")).toHaveClass("btn-primary");
  });

  it.each<[string, Parameters<typeof fakeServer>[0]]>([
    ["a Telegram bot", { bots: [bot] }],
    ["a WhatsApp number", { whatsapp: [{ id: "wa-1", status: "connected" }] }],
    [
      "a Zalo Official Account",
      { zalo: [{ id: "oa-1", status: "connected" }] },
    ],
  ])("steps back once %s exists", async (_, held) => {
    const { client } = mountWith(fakeServer(held), <AddCustomerChannel />);
    await settled(client);
    expect(button("addChannel.open")).not.toHaveClass("btn-primary");
  });

  it("is hidden when the installation does not serve messaging channels", async () => {
    const { client } = mountWith(
      fakeServer({ bots: "off" }),
      <AddCustomerChannel />,
    );
    await settled(client);
    expect(
      screen.queryByRole("button", { name: en["addChannel.open"] }),
    ).not.toBeInTheDocument();
  });
});

describe("choosing how customers reach you", () => {
  const cards = [
    en["connectors.telegramTitle"],
    en["addChannel.account.name"],
    en["connectors.business.whatsapp"],
    en["connectors.business.zalo"],
  ];

  it("offers the four channels and holds Next until one is picked", async () => {
    const { user, client } = mountDialog(fakeServer());
    await waitFor(() => {
      for (const key of [
        ["channel-connections"],
        ["business-accounts", "whatsapp"],
        ["business-accounts", "zalo-oa"],
      ]) {
        expect(client.getQueryState(key)?.status).toBe("success");
      }
    });
    for (const name of cards) {
      expect(
        screen.getByRole("radio", { name: new RegExp(name) }),
      ).toBeEnabled();
    }
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByText(en["addChannel.pick"])).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: new RegExp(cards[2]) }));
    expect(takesPress(nextButton())).toBe(true);
  });

  it("says who reads each channel and where staff reply", async () => {
    mountDialog(fakeServer());
    for (const key of [
      "addChannel.bot.choice",
      "addChannel.account.choice",
      "addChannel.whatsapp.choice",
      "addChannel.zalo.choice",
    ] as const) {
      expect(await screen.findByText(en[key])).toBeInTheDocument();
    }
  });

  it("refuses a channel this installation cannot connect, naming that channel", async () => {
    const { client } = mountDialog(fakeServer({ bots: "off", zalo: "off" }));
    await waitFor(() =>
      expect(screen.getAllByText(en["addChannel.telegramOff"])).toHaveLength(2),
    );
    expect(await screen.findByText(en["addChannel.zaloOff"])).toBeVisible();
    // A WhatsApp answer still on its way shows no refusal either.
    await waitFor(() =>
      expect(
        client.getQueryState(businessAccountsKey("whatsapp"))?.status,
      ).toBe("success"),
    );
    expect(screen.queryByText(en["addChannel.whatsappOff"])).toBeNull();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[0]) }),
    ).toBeDisabled();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[1]) }),
    ).toBeDisabled();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[2]) }),
    ).toBeEnabled();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[3]) }),
    ).toBeDisabled();
  });

  it("offers no second Telegram bot once one is set up", async () => {
    mountDialog(fakeServer({ bots: [bot] }));
    expect(await screen.findByText(en["addChannel.botExists"])).toBeVisible();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[0]) }),
    ).toBeDisabled();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[1]) }),
    ).toBeEnabled();
  });

  it("names WhatsApp when this installation cannot connect it", async () => {
    mountDialog(fakeServer({ whatsapp: "off" }));
    expect(await screen.findByText(en["addChannel.whatsappOff"])).toBeVisible();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[2]) }),
    ).toBeDisabled();
  });

  it("holds Next on a channel whose availability could not be read", async () => {
    const { user } = mountDialog(fakeServer({ zalo: 500 }));
    await user.click(
      await screen.findByRole("radio", { name: new RegExp(cards[3]) }),
    );
    expect(
      await screen.findByText(en["channelLink.refused.providerUnreachable"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByText(en["addChannel.checkingChannel"]),
    ).toBeInTheDocument();
  });

  it("holds Next again when a later availability read fails", async () => {
    const server = fakeServer();
    const { user, poll } = mountDialog(server);
    await user.click(
      await screen.findByRole("radio", { name: new RegExp(cards[3]) }),
    );
    await waitFor(() => expect(takesPress(nextButton())).toBe(true));
    server.zalo = 500;
    await poll();
    expect(
      await screen.findByText(en["channelLink.refused.providerUnreachable"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("walks into the chosen channel and back out of it", async () => {
    const { user } = mountDialog(fakeServer());
    await user.click(
      await screen.findByRole("radio", { name: new RegExp(cards[3]) }),
    );
    await waitFor(() => expect(takesPress(nextButton())).toBe(true));
    await user.click(nextButton());
    const heading = await screen.findByRole("heading", { name: cards[3] });
    expect(heading).toHaveFocus();
    const trail = screen.getByRole("list", { name: en["addChannel.progress"] });
    expect(
      within(trail)
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual([
      expect.stringContaining(en["addChannel.step.zaloApp"]),
      expect.stringContaining(en["addChannel.step.webhook"]),
      expect.stringContaining(en["addChannel.step.connect"]),
      expect.stringContaining(en["addChannel.step.firstMessage"]),
    ]);
    await user.click(nextButton());
    expect(
      await screen.findByText(en["addChannel.zalo.secretKeyHelp"]),
    ).toBeVisible();
    await user.click(button("addChannel.back"));
    await user.click(button("addChannel.back"));
    expect(
      await screen.findByRole("heading", { name: en["addChannel.title"] }),
    ).toHaveFocus();
    expect(
      screen.getByRole("radio", { name: new RegExp(cards[3]) }),
    ).toBeChecked();
  });

  it("closes on Cancel", async () => {
    const { user, onClose } = mountDialog(fakeServer());
    await user.click(await findButton("create.cancel"));
    expect(onClose).toHaveBeenCalledOnce();
  });
});
