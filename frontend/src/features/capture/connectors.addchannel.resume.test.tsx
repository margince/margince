/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { en } from "../../i18n/en";
import { hashWithParams, replaceDial } from "../../lib/urlstate";
import { AddChannelDialog } from "./connectors.addchannel";
import { useFlowAddress } from "./connectors.addchannel.address";
import {
  bot,
  button,
  CHANNELS_PAGE,
  connectInDialog,
  copy,
  type FakeServer,
  fakeServer,
  findButton,
  metaNumber,
  mountWith,
  nextButton,
  pendingLink,
  updateAccount,
  WEBHOOK,
  WHATSAPP_FIELDS,
} from "./connectors.addchannel.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const number = {
  id: "wa-1",
  displayPhoneNumber: metaNumber.displayPhoneNumber,
  webhookUrl: `${WEBHOOK}/whatsapp`,
};

function pageAt(dials: Record<string, string>) {
  return hashWithParams(CHANNELS_PAGE, new Map(Object.entries(dials)));
}

/** The page's own Add customer channel button, beside the flow it opens. */
function Page() {
  const flow = useFlowAddress();
  return (
    <>
      <button type="button" onClick={() => flow.open("button")}>
        {en["addChannel.open"]}
      </button>
      <AddChannelDialog />
    </>
  );
}

function mountAt(server: FakeServer, dials: Record<string, string>) {
  return mountWith(server, <Page />, undefined, pageAt(dials));
}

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

const ON_WEBHOOK = {
  add_from: "button",
  add_channel: "whatsapp",
  add_step: "webhook",
  add_account: "wa-1",
};

describe("a flow the address names", () => {
  it("opens a reload on the webhook of the number it connected, and ticks Meta's check", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { user, poll } = mountAt(server, ON_WEBHOOK);
    expect(
      await screen.findByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
      }),
    ).toHaveTextContent(`${WEBHOOK}/whatsapp`);
    // The connect's answer is gone after a reload, so the token is asked for.
    await user.click(button("connectors.business.showVerifyToken"));
    expect(
      await screen.findByRole("textbox", {
        name: en["connectors.business.verifyToken"],
      }),
    ).toHaveTextContent("demo-verification-again");
    expect(
      screen.getByText(en["addChannel.whatsapp.waitVerify"]),
    ).toBeVisible();
    updateAccount(server, "whatsapp", {
      webhookVerifiedAt: "2026-03-04T09:30:00Z",
    });
    await poll();
    expect(
      await screen.findByText(
        /^A check with this number’s verify token reached Margince /,
      ),
    ).toBeVisible();
    expect(
      screen.queryByText(en["addChannel.whatsapp.waitVerify"]),
    ).not.toBeInTheDocument();
    // The pasted values fold; Meta's check says nothing of the message fields
    // or whether the app is published.
    expect(
      screen.getByText(en["addChannel.whatsapp.webhookAgain"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["connectors.business.metaFields"]),
    ).toBeVisible();
    expect(
      screen.getByText(en["connectors.business.metaTestNumber"]),
    ).toBeVisible();
    expect(
      screen.getByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
        hidden: true,
      }),
    ).not.toBeVisible();
  });

  it("keeps its place on a close, so opening it again resumes the number", async () => {
    const { user } = mountAt(fakeServer({ whatsapp: [number] }), ON_WEBHOOK);
    await findButton("connectors.business.showVerifyToken");
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["common.close"],
      }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(globalThis.location.hash).not.toContain("add_from");
    await user.click(button("addChannel.open"));
    expect(
      await findButton("connectors.business.showVerifyToken"),
    ).toBeVisible();
    expect(trailState(en["addChannel.step.webhook"])).toBe("current");
  });

  it("resumes a number Meta connected on its test message, past the webhook", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { user } = mountAt(server, {
      ...ON_WEBHOOK,
      add_step: "message",
      add_via: "meta",
    });
    expect(
      await screen.findByText(
        copy("addChannel.whatsapp.signupDone", {
          number: metaNumber.displayPhoneNumber,
        }),
      ),
    ).toBeVisible();
    expect(trailState(en["addChannel.step.webhook"])).toBe("done");
    await user.click(button("addChannel.back"));
    expect(trailState(en["addChannel.step.connect"])).toBe("current");
    // The trail marks a step the number had no need of only once it is past.
    expect(trailState(en["addChannel.step.webhook"])).toBe("open");
    expect(
      screen.queryByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
      }),
    ).not.toBeInTheDocument();
    // Asking Meta again can subscribe the app, so it waits for the press.
    const checkAgain = await findButton("connectors.check.again");
    expect(server.writes).toEqual([]);
    expect(takesPress(nextButton())).toBe(true);
    await user.click(checkAgain);
    await waitFor(() =>
      expect(server.writes).toEqual([
        "POST /channel-connections/whatsapp/wa-1/setup",
      ]),
    );
  });

  it("starts the connect again when the number it names is gone, and a number entered by hand gets the webhook", async () => {
    const server = fakeServer();
    const { user } = mountAt(server, {
      ...ON_WEBHOOK,
      add_step: "message",
      add_via: "meta",
    });
    await user.click(await findButton("addChannel.whatsapp.manual"));
    expect(trailState(en["addChannel.step.connect"])).toBe("current");
    expect(globalThis.location.hash).toContain("add_step=connect");
    expect(globalThis.location.hash).not.toMatch(/add_account|add_via/);
    await connectInDialog(
      user,
      WHATSAPP_FIELDS,
      "connectors.whatsapp.verifyAndConnect",
    );
    await user.click(await findButton("connectors.check.again"));
    await user.click(nextButton());
    expect(
      await screen.findByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
      }),
    ).toHaveTextContent(`${WEBHOOK}/whatsapp`);
    expect(trailState(en["addChannel.step.webhook"])).toBe("current");
    expect(globalThis.location.hash).toContain("add_account=wa-new");
    expect(globalThis.location.hash).not.toContain("add_via");
  });
});

describe("a Telegram flow the address names", () => {
  const ON_APPROVE = {
    add_from: "button",
    add_channel: "account",
    add_step: "approve",
    add_account: pendingLink.id,
  };

  it("opens a reload on the approval of the link it picked", async () => {
    mountAt(fakeServer({ bots: [bot], links: [pendingLink] }), ON_APPROVE);
    expect(await findButton("connectors.tgbiz.approve")).toBeVisible();
    expect(trailState(en["addChannel.step.approve"])).toBe("current");
  });

  it("opens a reload on the test message of the approved link", async () => {
    const approved = { ...pendingLink, status: "connected" as const };
    mountAt(fakeServer({ bots: [bot], links: [approved] }), {
      ...ON_APPROVE,
      add_step: "message",
    });
    expect(
      await screen.findByText(
        copy("addChannel.account.send", { owner: pendingLink.ownerLabel }),
      ),
    ).toBeVisible();
  });

  it("drops a pick made under another link once the address names a new one", async () => {
    const named = {
      ...pendingLink,
      id: "a-named-link",
      ownerLabel: "Jonas Weiss",
    };
    const next = { ...pendingLink, id: "a-next-link", ownerLabel: "Mai Tran" };
    const { user } = mountAt(
      fakeServer({ bots: [bot], links: [pendingLink, named, next] }),
      { ...ON_APPROVE, add_step: "owner", add_account: named.id },
    );
    const which = await screen.findByRole("group", {
      name: en["addChannel.account.whichLink"],
    });
    await user.click(
      within(which).getByRole("radio", { name: pendingLink.ownerLabel }),
    );
    act(() => replaceDial("add_account", next.id));
    expect(
      within(which).getByRole("radio", { name: next.ownerLabel }),
    ).toBeChecked();
  });

  it("goes back to the owner's link when the link it names went", async () => {
    mountAt(fakeServer({ bots: [bot], links: [pendingLink] }), {
      ...ON_APPROVE,
      add_account: "a-link-that-went",
    });
    expect(
      await screen.findByText(
        copy("addChannel.account.linkReceived", {
          owner: pendingLink.ownerLabel,
        }),
      ),
    ).toBeVisible();
    expect(trailState(en["addChannel.step.ownerLinks"])).toBe("current");
    expect(globalThis.location.hash).not.toContain("add_account");
  });

  it("goes back to the token when the bot a later step names is gone", async () => {
    mountAt(fakeServer({ bots: [] }), {
      add_from: "button",
      add_channel: "bot",
      add_step: "checks",
      add_account: bot.id,
    });
    expect(await findButton("addChannel.bot.paste")).toBeVisible();
    expect(trailState(en["addChannel.step.token"])).toBe("current");
    expect(nextButton()).toHaveAttribute("aria-disabled", "true");
  });

  it("goes back to the token when another bot replaced the one a later step names", async () => {
    mountAt(fakeServer({ bots: [{ ...bot, id: "bot-2" }] }), {
      add_from: "button",
      add_channel: "bot",
      add_step: "message",
      add_account: bot.id,
    });
    await waitFor(() => {
      expect(trailState(en["addChannel.step.token"])).toBe("current");
    });
    expect(globalThis.location.hash).not.toContain("add_account");
  });
});

describe("Zalo's webhook check", () => {
  const ON_ZALO_WEBHOOK = {
    add_from: "button",
    add_channel: "zalo",
    add_step: "webhook",
  };

  it("ticks only a check newer than the step's opening", async () => {
    const server = fakeServer({ zaloReachedAt: "2026-03-04T09:00:00Z" });
    const { poll } = mountAt(server, ON_ZALO_WEBHOOK);
    // The URL comes with the first read, which sets the step's baseline.
    expect(await screen.findByText(`${WEBHOOK}/zalo-oa`)).toBeVisible();
    expect(screen.getByText(en["addChannel.zalo.waitReach"])).toBeVisible();
    server.zaloReachedAt = "2026-03-04T09:30:00Z";
    await poll();
    expect(
      await screen.findByText(/^A check reached the webhook URL on /),
    ).toBeVisible();
  });

  it("ticks a check that came while the steps were closed", async () => {
    const server = fakeServer();
    const { user, client } = mountAt(server, ON_ZALO_WEBHOOK);
    expect(await screen.findByText(`${WEBHOOK}/zalo-oa`)).toBeVisible();
    await waitFor(() => {
      expect(globalThis.location.hash).toContain("add_since=none");
    });
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["common.close"],
      }),
    );
    server.zaloReachedAt = "2026-03-04T09:30:00Z";
    // The page's own cards read the list meanwhile, so the reopened step's
    // first read already holds the new check.
    await act(() => client.refetchQueries());
    await user.click(button("addChannel.open"));
    expect(
      await screen.findByText(/^A check reached the webhook URL on /),
    ).toBeVisible();
  });

  it("takes no start from a read that could not see the check, so an old check never ticks", async () => {
    const server = fakeServer({
      zaloReachedAt: "2026-03-04T09:00:00Z",
      zaloUnread: true,
    });
    const { poll } = mountAt(server, ON_ZALO_WEBHOOK);
    expect(await screen.findByText(`${WEBHOOK}/zalo-oa`)).toBeVisible();
    expect(globalThis.location.hash).not.toContain("add_since");
    server.zaloUnread = false;
    await poll();
    await waitFor(() => {
      expect(globalThis.location.hash).toContain("add_since=2026-03-04");
    });
    expect(screen.getByText(en["addChannel.zalo.waitReach"])).toBeVisible();
    server.zaloReachedAt = "2026-03-04T09:30:00Z";
    await poll();
    expect(
      await screen.findByText(/^A check reached the webhook URL on /),
    ).toBeVisible();
  });

  it("waits while no check has reached it at all", async () => {
    const { poll } = mountAt(fakeServer(), ON_ZALO_WEBHOOK);
    expect(await screen.findByText(`${WEBHOOK}/zalo-oa`)).toBeVisible();
    await poll();
    expect(screen.getByText(en["addChannel.zalo.waitReach"])).toBeVisible();
    expect(
      screen.queryByText(/^A check reached the webhook URL on /),
    ).toBeNull();
  });
});
