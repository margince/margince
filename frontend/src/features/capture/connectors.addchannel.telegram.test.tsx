/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { stubClipboard } from "../../design-system/clipboard-testing";
import { takesPress } from "../../design-system/pressable";
import { en } from "../../i18n/en";
import { ECHO_WAIT_MS } from "./connectors.addchannel.model";
import { ArrivalSteps } from "./connectors.addchannel.parts";
import {
  bot,
  button,
  copy,
  type FakeServer,
  fakeServer,
  findButton,
  healthySetup,
  mountDialog,
  mountWith,
  nextButton,
  pendingLink,
  team,
  traceEntry,
} from "./connectors.addchannel.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const botConnected = copy("addChannel.bot.connected", {
  username: bot.channelLabel,
});

// How often the flow read the bots, which is where Margince's polls show.
const botReads = (server: FakeServer) =>
  server.readPaths.filter((path) => path === "/channel-connections").length;

describe("connecting a Telegram bot", () => {
  it("takes the token in the existing connect dialog", async () => {
    const server = fakeServer();
    const { user } = mountDialog(server, "bot");
    await user.click(await findButton("addChannel.bot.paste"));
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    const dialog = await screen.findByRole("dialog", {
      name: en["connectors.telegramModalTitle"],
    });
    await user.type(
      within(dialog).getByLabelText(en["connectors.telegramBotToken"], {
        exact: false,
      }),
      "123:demo-token",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: en["connectors.telegramSubmitCta"],
      }),
    );
    await user.click(await findButton("webhooks.secret.done"));
    expect(await screen.findByText(botConnected)).toBeVisible();
    expect(server.writes).toEqual(["POST /channel-connections"]);
    expect(takesPress(nextButton())).toBe(true);
    expect(await findButton("connectors.telegramEditToken")).toHaveFocus();
  });

  it("goes on once Telegram says the bot can poll", async () => {
    const { user } = mountDialog(fakeServer({ bots: [bot] }), "bot");
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(
      await screen.findByText(en["connectors.telegramSetup.businessOn"]),
    ).toBeVisible();
    await waitFor(() => expect(takesPress(nextButton())).toBe(true));
  });

  it.each([
    [
      "a webhook takes the updates",
      { ...healthySetup, webhookRegistered: true },
    ],
    ["Telegram refuses the token", { tokenAccepted: false }],
  ])("holds the checks when %s", async (_, setup) => {
    const { user } = mountDialog(fakeServer({ bots: [bot], setup }), "bot");
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(await screen.findByText(en["addChannel.fixFirst"])).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("calls the wait for a bot's first poll normal while the server does", async () => {
    const { user } = mountDialog(
      fakeServer({
        bots: [{ ...bot, lastPolledAt: null, pollingStopped: false }],
      }),
      "bot",
    );
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(
      await screen.findByText(en["connectors.telegramFirstPoll"]),
    ).toBeVisible();
    expect(screen.queryByText(en["connectors.telegramNeverPolled"])).toBeNull();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("asks for the worker once the server calls the first poll late, and reads the bot again on Check again", async () => {
    const late = { ...bot, lastPolledAt: null, pollingStopped: true };
    const server = fakeServer({ bots: [late] });
    const { user } = mountDialog(server, "bot");
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(
      await screen.findByText(en["connectors.telegramNeverPolled"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    const before = botReads(server);
    server.bots = [{ ...bot, pollingStopped: false }];
    await user.click(button("connectors.check.again"));
    await waitFor(() => expect(botReads(server)).toBeGreaterThan(before));
    await waitFor(() => expect(takesPress(nextButton())).toBe(true));
  });

  it("reads a bot waiting for its first poll again within seconds", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const waiting = { ...bot, lastPolledAt: null, pollingStopped: false };
      const server = fakeServer({ bots: [waiting] });
      const { user } = mountDialog(server, "bot", {
        advanceTimers: vi.advanceTimersByTime,
      });
      await user.click(await screen.findByText(botConnected).then(nextButton));
      await screen.findByText(en["connectors.telegramFirstPoll"]);
      server.bots = [{ ...bot, pollingStopped: false }];
      await act(() => vi.advanceTimersByTimeAsync(2500));
      await waitFor(() => expect(takesPress(nextButton())).toBe(true));
    } finally {
      vi.useRealTimers();
    }
  });

  it("holds the way on when Check again fails", async () => {
    const server = fakeServer({ bots: [bot] });
    const { user } = mountDialog(server, "bot");
    await user.click(await screen.findByText(botConnected).then(nextButton));
    await waitFor(() => expect(takesPress(nextButton())).toBe(true));
    server.setup = 502;
    await user.click(button("connectors.check.again"));
    expect(
      await screen.findByText(en["channelLink.refused.providerUnreachable"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("offers Replace token for the bot it has", async () => {
    const { user } = mountDialog(fakeServer({ bots: [bot] }), "bot");
    await screen.findByText(botConnected);
    await user.click(button("connectors.telegramEditToken"));
    expect(
      await screen.findByRole("dialog", {
        name: en["connectors.telegramEditTitle"],
      }),
    ).toBeVisible();
  });

  it("offers Replace token where Telegram refuses the token", async () => {
    const { user } = mountDialog(
      fakeServer({ bots: [bot], setup: { tokenAccepted: false } }),
      "bot",
    );
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(
      await screen.findByText(en["connectors.telegramSetup.tokenRefused"]),
    ).toBeVisible();
    await user.click(button("connectors.telegramEditToken"));
    expect(
      await screen.findByRole("dialog", {
        name: en["connectors.telegramEditTitle"],
      }),
    ).toBeVisible();
  });

  it("holds a bot another program reads, though Telegram's answers are clean", async () => {
    const { user } = mountDialog(
      fakeServer({ bots: [{ ...bot, status: "error" }] }),
      "bot",
    );
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(
      await screen.findByText(en["connectors.telegramSetup.businessOn"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["connectors.telegramRivalReason"]),
    ).toBeVisible();
    expect(screen.getByText(en["addChannel.fixFirst"])).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    await user.click(button("connectors.telegramEditToken"));
    expect(
      await screen.findByRole("dialog", {
        name: en["connectors.telegramEditTitle"],
      }),
    ).toBeVisible();
  });

  it("says when Telegram could not be asked", async () => {
    const { user } = mountDialog(
      fakeServer({ bots: [bot], setup: 502 }),
      "bot",
    );
    await user.click(await screen.findByText(botConnected).then(nextButton));
    expect(
      await screen.findByText(en["channelLink.refused.providerUnreachable"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });
});

async function toFirstMessage(server: ReturnType<typeof fakeServer>) {
  const mounted = mountDialog(server, "bot");
  await screen.findByText(botConnected);
  await mounted.user.click(nextButton());
  await waitFor(() => expect(takesPress(nextButton())).toBe(true));
  await mounted.user.click(nextButton());
  return mounted;
}

describe("the bot's first message", () => {
  it("invites no test until the earlier activity is read", () => {
    const send = copy("addChannel.bot.send", { username: bot.channelLabel });
    mountWith(
      fakeServer(),
      <ArrivalSteps
        arrival={{ state: "starting" }}
        send={send}
        late={en["addChannel.bot.late"]}
      />,
    );
    expect(screen.getByText(en["addChannel.preparingTitle"])).toBeVisible();
    expect(screen.queryByText(en["addChannel.testTitle"])).toBeNull();
    expect(screen.queryByText(send)).toBeNull();
  });

  it("says what to check once it has listened three minutes for nothing", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const send = copy("addChannel.bot.send", { username: bot.channelLabel });
      const late = en["addChannel.bot.late"];
      mountWith(
        fakeServer(),
        <ArrivalSteps
          arrival={{ state: "listening" }}
          send={send}
          late={late}
        />,
      );
      expect(screen.getByText(send)).toBeVisible();
      await act(() => vi.advanceTimersByTimeAsync(ECHO_WAIT_MS - 20_000));
      expect(screen.queryByText(late, { exact: false })).toBeNull();
      await act(() => vi.advanceTimersByTimeAsync(20_000));
      expect(screen.getByText(late, { exact: false })).toBeVisible();
    } finally {
      vi.useRealTimers();
    }
  });

  it("is filed once the bot carries a new message", async () => {
    const earlier = traceEntry("e-old", "captured");
    const server = fakeServer({ bots: [bot], activity: [earlier] });
    const { poll, onClose } = await toFirstMessage(server);
    expect(await screen.findByText(en["addChannel.listening"])).toBeVisible();
    expect(
      screen.getByText(
        copy("addChannel.bot.send", { username: bot.channelLabel }),
      ),
    ).toBeVisible();
    await poll();
    expect(screen.getByText(en["addChannel.listening"])).toBeVisible();
    expect(nextButton()).toHaveAccessibleName(en["addChannel.done"]);
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    server.activity = [traceEntry("e-new", "captured"), earlier];
    await poll();
    expect(await screen.findByText(/^Received .* and filed$/)).toBeVisible();
    expect(
      screen.getByText(en["captureActivity.outcome.captured"], {
        exact: false,
      }),
    ).toBeVisible();
    const live = copy("addChannel.live", {
      channel: en["connectors.telegramTitle"],
    });
    expect(screen.queryByText(live)).toBeNull();
    // Clicked and read in one synchronous run, so the toast's dismissal timer cannot fire in between.
    fireEvent.click(nextButton());
    expect(onClose).toHaveBeenCalledOnce();
    expect(screen.getByText(live)).toBeVisible();
  });

  it("says why a new message was not filed", async () => {
    const server = fakeServer({ bots: [bot] });
    const { poll } = await toFirstMessage(server);
    await screen.findByText(en["addChannel.listening"]);
    server.activity = [traceEntry("e-new", "fault")];
    await poll();
    expect(await screen.findByText(/^Received .*, not filed$/)).toBeVisible();
    expect(
      screen.getByText(en["captureActivity.outcome.fault"], { exact: false }),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("lets a reader without the capture activity finish on trust, unconfirmed", async () => {
    const server = fakeServer({
      bots: [bot],
      grants: { channel_connection: ["read", "create", "update"] },
    });
    const { user, onClose, onDone } = await toFirstMessage(server);
    expect(
      await screen.findByText(en["addChannel.bot.noActivityAccess"]),
    ).toBeVisible();
    expect(takesPress(nextButton())).toBe(true);
    expect(server.writes).toEqual([]);
    expect(onDone).not.toHaveBeenCalled();
    await user.click(nextButton());
    expect(onDone).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalledOnce();
    expect(
      screen.queryByText(
        copy("addChannel.live", { channel: en["connectors.telegramTitle"] }),
      ),
    ).toBeNull();
  });
});

describe("before a Telegram account links the bot", () => {
  it("asks for a bot first and opens the bot's connect dialog", async () => {
    const { user } = mountDialog(fakeServer(), "account");
    expect(
      await screen.findByText(en["addChannel.account.botMissing"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["addChannel.account.businessUnchecked"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    await user.click(button("addChannel.account.connectBot"));
    expect(
      await screen.findByRole("dialog", {
        name: en["connectors.telegramModalTitle"],
      }),
    ).toBeVisible();
  });

  it("keeps the connect dialog's confirmation once the new bot is listed", async () => {
    const server = fakeServer();
    const { user } = mountDialog(server, "account");
    await user.click(await findButton("addChannel.account.connectBot"));
    const dialog = await screen.findByRole("dialog", {
      name: en["connectors.telegramModalTitle"],
    });
    await user.type(
      within(dialog).getByLabelText(en["connectors.telegramBotToken"], {
        exact: false,
      }),
      "123:demo-token",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: en["connectors.telegramSubmitCta"],
      }),
    );
    expect(
      await screen.findByText(
        copy("addChannel.account.botOk", { username: bot.channelLabel }),
      ),
    ).toBeInTheDocument();
    expect(button("webhooks.secret.done")).toBeVisible();
    expect(server.writes).toEqual(["POST /channel-connections"]);
  });

  it("names a bot that stopped reading and offers to replace its token", async () => {
    const { user } = mountDialog(
      fakeServer({ bots: [{ ...bot, status: "error" }] }),
      "account",
    );
    expect(
      await screen.findByText(
        copy("addChannel.account.botStopped", { username: bot.channelLabel }),
      ),
    ).toBeVisible();
    expect(
      screen.getByText(en["connectors.telegramRivalReason"]),
    ).toBeVisible();
    await user.click(button("connectors.telegramEditToken"));
    expect(
      await screen.findByRole("dialog", {
        name: en["connectors.telegramEditTitle"],
      }),
    ).toBeVisible();
  });

  it("holds a bot whose webhook takes its updates until checked again", async () => {
    const server = fakeServer({
      bots: [bot],
      setup: { ...healthySetup, webhookRegistered: true },
    });
    const { user } = mountDialog(server, "account");
    expect(
      await screen.findByText(en["connectors.telegramSetup.webhookSet"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    server.setup = healthySetup;
    await user.click(button("connectors.check.again"));
    expect(
      await screen.findByText(
        copy("addChannel.account.botOk", { username: bot.channelLabel }),
      ),
    ).toBeVisible();
    await waitFor(() => expect(takesPress(nextButton())).toBe(true));
  });

  it("holds a bot that has not polled lately and says since when", async () => {
    const stale = new Date(Date.now() - 45 * 60_000).toISOString();
    mountDialog(
      fakeServer({
        bots: [{ ...bot, lastPolledAt: stale, pollingStopped: true }],
      }),
      "account",
    );
    expect(
      await screen.findByText(
        copy("addChannel.account.botStopped", { username: bot.channelLabel }),
      ),
    ).toBeVisible();
    expect(
      screen.getByText(/has not read this bot’s messages since/),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("calls the wait for a bot's first poll normal before the account links it", async () => {
    mountDialog(
      fakeServer({
        bots: [{ ...bot, lastPolledAt: null, pollingStopped: false }],
      }),
      "account",
    );
    expect(
      await screen.findByText(en["connectors.telegramFirstPoll"]),
    ).toBeVisible();
    expect(
      screen.getByText(
        copy("addChannel.account.botFirstPoll", { username: bot.channelLabel }),
      ),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("stops reading a bot often once it is parked before its first poll", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const server = fakeServer({
        bots: [{ ...bot, status: "reauth_required", lastPolledAt: null }],
      });
      mountDialog(server, "account");
      await screen.findByText(
        copy("addChannel.account.botStopped", { username: bot.channelLabel }),
      );
      const before = botReads(server);
      await act(() => vi.advanceTimersByTimeAsync(5000));
      expect(botReads(server)).toBe(before);
    } finally {
      vi.useRealTimers();
    }
  });

  it("reads the bot again when Check again is pressed before the account links it", async () => {
    const server = fakeServer({
      bots: [{ ...bot, lastPolledAt: null, pollingStopped: true }],
    });
    const { user } = mountDialog(server, "account");
    expect(
      await screen.findByText(en["connectors.telegramNeverPolled"]),
    ).toBeVisible();
    const before = botReads(server);
    server.bots = [{ ...bot, pollingStopped: false }];
    const [botCheck] = screen.getAllByRole("button", {
      name: en["connectors.check.again"],
    });
    await user.click(botCheck);
    await waitFor(() => expect(botReads(server)).toBeGreaterThan(before));
    expect(
      await screen.findByText(
        copy("addChannel.account.botOk", { username: bot.channelLabel }),
      ),
    ).toBeVisible();
  });

  it("reads a bot waiting for its first poll again within seconds before the account links it", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const server = fakeServer({
        bots: [{ ...bot, lastPolledAt: null, pollingStopped: false }],
      });
      mountDialog(server, "account");
      await screen.findByText(en["connectors.telegramFirstPoll"]);
      server.bots = [{ ...bot, pollingStopped: false }];
      await act(() => vi.advanceTimersByTimeAsync(2500));
      expect(
        await screen.findByText(
          copy("addChannel.account.botOk", { username: bot.channelLabel }),
        ),
      ).toBeVisible();
    } finally {
      vi.useRealTimers();
    }
  });

  it("asks for Business Mode and checks it again on request", async () => {
    const server = fakeServer({
      bots: [bot],
      setup: { ...healthySetup, businessMode: false },
    });
    const { user } = mountDialog(server, "account");
    expect(
      await screen.findByText(en["connectors.telegramSetup.businessOff"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    server.setup = healthySetup;
    await user.click(button("connectors.check.again"));
    expect(
      await screen.findByText(en["connectors.telegramSetup.businessOn"]),
    ).toBeVisible();
    expect(screen.getByText(team.name)).toBeVisible();
    expect(takesPress(nextButton())).toBe(true);
  });

  it("says when Business Mode could not be read", async () => {
    mountDialog(fakeServer({ bots: [bot], setup: 502 }), "account");
    expect(
      await screen.findByText(en["addChannel.account.businessUnread"]),
    ).toBeVisible();
  });

  it("says when Telegram refuses the bot's token", async () => {
    mountDialog(
      fakeServer({ bots: [bot], setup: { tokenAccepted: false } }),
      "account",
    );
    expect(
      await screen.findByText(en["connectors.telegramSetup.tokenRefused"]),
    ).toBeVisible();
  });

  it("asks for a team when none exists", async () => {
    mountDialog(fakeServer({ bots: [bot], teams: [] }), "account");
    expect(
      await screen.findByText(en["addChannel.account.teamsNone"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["addChannel.account.teamsNoneHelp"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });
});

async function toOwnerLinks(server: ReturnType<typeof fakeServer>) {
  const mounted = mountDialog(server, "account");
  await screen.findByText(en["connectors.telegramSetup.businessOn"]);
  await waitFor(() => expect(takesPress(nextButton())).toBe(true));
  await mounted.user.click(nextButton());
  return mounted;
}

describe("the owner's link and its approval", () => {
  it("waits for the link, then approves it with a team", async () => {
    const server = fakeServer({ bots: [bot] });
    const { poll, user } = await toOwnerLinks(server);
    expect(
      await screen.findByText(en["addChannel.account.waitLink"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    server.links = [pendingLink];
    await poll();
    expect(
      await screen.findByText(
        copy("addChannel.account.linkReceived", {
          owner: pendingLink.ownerLabel,
        }),
      ),
    ).toBeVisible();
    await user.click(nextButton());
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
    await user.click(button("connectors.tgbiz.approve"));
    const dialog = await screen.findByRole("dialog", {
      name: new RegExp(pendingLink.ownerLabel),
    });
    await user.click(within(dialog).getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: team.name }));
    await user.click(
      within(dialog).getByRole("button", {
        name: en["connectors.tgbiz.approve"],
      }),
    );
    expect(
      await screen.findByText(
        copy("addChannel.account.approved", { owner: pendingLink.ownerLabel }),
      ),
    ).toBeVisible();
    expect(server.writes).toEqual([
      `POST /channel-connections/telegram-business/${pendingLink.id}/approve`,
    ]);
    expect(takesPress(nextButton())).toBe(true);
    await user.click(button("addChannel.back"));
    expect(
      await screen.findByText(
        copy("addChannel.account.linkReceived", {
          owner: pendingLink.ownerLabel,
        }),
      ),
    ).toBeVisible();
    expect(takesPress(nextButton())).toBe(true);
  });

  it("lists the owner's three steps in Telegram, with the bot name to copy", async () => {
    await toOwnerLinks(fakeServer({ bots: [bot] }));
    const steps = await screen.findByRole("list", {
      name: en["connectors.tgbiz.stepsTitle"],
    });
    expect(steps.tagName).toBe("OL");
    const [opens, enters, chooses, ...rest] =
      within(steps).getAllByRole("listitem");
    expect(rest).toEqual([]);
    expect(opens).toHaveTextContent(en["connectors.tgbiz.ownerOpen"]);
    expect(opens).toHaveTextContent(en["connectors.tgbiz.ownerOpenHelp"]);
    expect(enters).toHaveTextContent(en["connectors.tgbiz.ownerEnter"]);
    expect(enters).toHaveTextContent(`@${bot.channelLabel}`);
    expect(
      within(enters).getByRole("button", {
        name: en["addChannel.account.copyBotName"],
      }),
    ).toBeVisible();
    expect(chooses).toHaveTextContent(en["connectors.tgbiz.ownerChoose"]);
  });

  it("copies the bot name the owner searches for", async () => {
    const { user } = await toOwnerLinks(fakeServer({ bots: [bot] }));
    const clipboard = stubClipboard("accepts");
    await user.click(await findButton("addChannel.account.copyBotName"));
    expect(
      await screen.findByRole("button", {
        name: copy("connectors.business.copiedField", {
          field: en["addChannel.account.botName"],
        }),
      }),
    ).toBeVisible();
    expect(clipboard.written).toEqual([`@${bot.channelLabel}`]);
  });

  it("asks which account when several links wait", async () => {
    const newer = {
      ...pendingLink,
      id: "018f3a1b-0000-7000-8000-0000000000b2",
      ownerLabel: "Jonas Weiss",
      connectedAt: "2026-03-05T10:00:00Z",
    };
    const { user } = await toOwnerLinks(
      fakeServer({ bots: [bot], links: [pendingLink, newer] }),
    );
    const which = await screen.findByRole("group", {
      name: en["addChannel.account.whichLink"],
    });
    expect(
      within(which).getByRole("radio", { name: newer.ownerLabel }),
    ).toBeChecked();
    await user.click(
      within(which).getByRole("radio", { name: pendingLink.ownerLabel }),
    );
    await user.click(nextButton());
    expect(
      await screen.findByRole("button", {
        name: en["connectors.tgbiz.approve"],
      }),
    ).toBeVisible();
    await user.click(button("connectors.tgbiz.approve"));
    expect(
      await screen.findByRole("dialog", {
        name: new RegExp(pendingLink.ownerLabel),
      }),
    ).toBeVisible();
  });

  it("says a link that was switched off cannot be approved", async () => {
    const server = fakeServer({ bots: [bot], links: [pendingLink] });
    const { poll, user } = await toOwnerLinks(server);
    await screen.findByText(
      copy("addChannel.account.linkReceived", {
        owner: pendingLink.ownerLabel,
      }),
    );
    await user.click(nextButton());
    server.links = [{ ...pendingLink, status: "disconnected" }];
    await poll();
    expect(
      await screen.findByText(en["connectors.tgbiz.offReason"]),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });
});

describe("the account's first message", () => {
  const approved = {
    ...pendingLink,
    status: "connected" as const,
    readerTeamId: team.id,
    lastReceivedAt: "2026-03-04T08:00:00Z",
    lastProcessedAt: "2026-03-04T08:00:00Z",
  };

  // The owner's link waits for approval when the flow reaches it; the
  // approval itself is walked in the case above.
  async function toAccountMessage(server: ReturnType<typeof fakeServer>) {
    server.links = [{ ...approved, status: "pending_approval" }];
    const mounted = await toOwnerLinks(server);
    await screen.findByText(
      copy("addChannel.account.linkReceived", { owner: approved.ownerLabel }),
    );
    server.links = [approved];
    await mounted.user.click(nextButton());
    await mounted.poll();
    await screen.findByText(
      copy("addChannel.account.approved", { owner: approved.ownerLabel }),
    );
    await mounted.user.click(nextButton());
    return mounted;
  }

  it("is filed once a newer receipt is processed", async () => {
    const server = fakeServer({ bots: [bot] });
    const { poll } = await toAccountMessage(server);
    expect(await screen.findByText(en["addChannel.listening"])).toBeVisible();
    server.links = [{ ...approved, lastReceivedAt: "2026-03-04T09:30:00Z" }];
    await poll();
    expect(await screen.findByText(en["addChannel.filing"])).toBeVisible();
    expect(screen.getByText(en["addChannel.filingHelp"])).toBeVisible();
    server.links = [
      {
        ...approved,
        lastReceivedAt: "2026-03-04T09:30:00Z",
        lastProcessedAt: "2026-03-04T09:31:00Z",
      },
    ];
    await poll();
    expect(await screen.findByText(/^Received .* and filed$/)).toBeVisible();
    expect(takesPress(nextButton())).toBe(true);
  });

  it("says what failed when the account carries an error", async () => {
    const server = fakeServer({ bots: [bot] });
    const { poll } = await toAccountMessage(server);
    await screen.findByText(en["addChannel.listening"]);
    server.links = [
      {
        ...approved,
        lastReceivedAt: "2026-03-04T09:30:00Z",
        lastErrorClass: "forbidden",
      },
    ];
    await poll();
    expect(await screen.findByText(/^Received .*, not filed$/)).toBeVisible();
    expect(
      screen.getByText(en["connectors.business.permissionHelp"], {
        exact: false,
      }),
    ).toBeVisible();
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });
});
