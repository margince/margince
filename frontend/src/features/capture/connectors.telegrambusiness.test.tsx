/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  bot,
  live,
  menuItem,
  off,
  openActions,
  otherTeam,
  pending,
  refusal,
  render,
  type StubOpts,
  stubApi,
  team,
  toastTone,
} from "./connectors.telegrambusiness.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Telegram Business accounts", () => {
  it("offers Set up under the bot while no account is linked", async () => {
    stubApi({});
    render();
    expect(
      await screen.findByRole("heading", {
        name: englishCopy["connectors.channel.businessGroup"],
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("button", { name: "Set up Telegram Business" }),
    ).toBeVisible();
    expect(screen.queryByTestId("telegram-business-connection")).toBeNull();
  });

  it("shows one row per status with its own badge and verbs", async () => {
    stubApi({ accounts: [pending, live, off] });
    const user = userEvent.setup();
    render();
    const rows = await screen.findAllByTestId("telegram-business-connection");
    expect(rows).toHaveLength(3);

    expect(within(rows[0]).getByText("Mira Keller")).toBeVisible();
    expect(
      within(rows[0]).getByText(englishCopy["connectors.tgbiz.statusPending"]),
    ).toBeVisible();
    expect(
      within(rows[0]).getByRole("button", { name: "Approve" }),
    ).toBeVisible();

    expect(
      within(rows[1]).getByText(englishCopy["connectors.business.awaiting"]),
    ).toBeVisible();
    expect(
      within(rows[1]).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
    await openActions(user, "Jonas Weiss");
    for (const key of [
      "connectors.telegramSetup.check",
      "connectors.business.setup",
      "connectors.tgbiz.changeReaders",
      "connectors.capture.pause",
      "connectors.disconnect",
    ] as const) {
      expect(await menuItem(key)).toBeVisible();
    }
    // Nothing failed, so there is nothing to retry.
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.business.retryEvents"],
      }),
    ).toBeNull();

    expect(
      within(rows[2]).getByText(
        englishCopy["connectors.business.disconnected"],
      ),
    ).toBeVisible();
    expect(within(rows[2]).getByText(/switched this link off/)).toBeVisible();
    expect(
      within(rows[2]).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
  });

  it("fills only Replace token while Telegram refuses the bot, and Approve once it does not", async () => {
    stubApi({
      accounts: [pending],
      bots: [{ ...bot, status: "reauth_required" }],
    });
    render();
    const approve = await screen.findByRole("button", {
      name: englishCopy["connectors.tgbiz.approve"],
    });
    expect(approve).not.toHaveClass("btn-primary");
    expect(
      screen.getByRole("button", {
        name: englishCopy["connectors.telegramEditToken"],
      }),
    ).toHaveClass("btn-primary");
    cleanup();

    stubApi({ accounts: [pending] });
    render();
    expect(
      await screen.findByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toHaveClass("btn-primary");
  });

  it("checks the bot and reopens the guided steps from an account row", async () => {
    stubApi({ accounts: [live] });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.telegramSetup.check"));
    expect(await screen.findByRole("dialog")).toBeVisible();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.business.setup"));
    expect(await screen.findByRole("dialog")).toBeVisible();
    expect(globalThis.location.hash).toContain("add_channel=account");
    globalThis.history.replaceState(null, "", "/");
  });

  it("shows the owner's steps to a reader who may not start the guided setup", async () => {
    stubApi({
      accounts: [live],
      me: meFixture({ allow: { channel_connection: ["read", "update"] } }),
    });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.business.setup"));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(englishCopy["connectors.tgbiz.stepsTitle"]),
    ).toBeVisible();
    expect(within(dialog).getByRole("textbox")).toHaveTextContent(
      `@${bot.channelLabel}`,
    );
    expect(globalThis.location.hash).not.toContain("add_channel");
  });

  it("offers a switched-off account no capture verbs", async () => {
    stubApi({ accounts: [off] });
    const user = userEvent.setup();
    render();
    await openActions(user, "Lena Brandt");
    expect(await menuItem("connectors.disconnect")).toBeVisible();
    for (const key of [
      "connectors.tgbiz.changeReaders",
      "connectors.capture.pause",
      "connectors.business.retryEvents",
    ] as const) {
      expect(
        screen.queryByRole("button", { name: englishCopy[key] }),
      ).toBeNull();
    }
  });

  async function openApprove(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    return screen.findByRole("dialog");
  }

  it("pauses capture for only the selected approved account", async () => {
    const other = { ...live, id: "other-business", ownerLabel: "Other owner" };
    const calls = stubApi({ accounts: [pending, live, other, off] });
    const user = userEvent.setup();
    render();

    const rows = await screen.findAllByTestId("telegram-business-connection");
    const resume = { name: englishCopy["connectors.capture.resume"] };
    for (const row of rows) {
      expect(within(row).queryByRole("button", resume)).toBeNull();
    }

    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.capture.pause"));
    expect(
      await screen.findByText(englishCopy["connectors.capture.paused"]),
    ).toBeVisible();
    expect(calls.bodies[`PATCH /${live.id}/capture`]).toEqual({
      enabled: false,
    });
    expect(
      await within(rows[1]).findByText(
        englishCopy["connectors.business.captureOff"],
      ),
    ).toBeVisible();
    expect(within(rows[1]).getByText(new RegExp(team.name))).toBeVisible();
    expect(within(rows[2]).queryByRole("button", resume)).toBeNull();
    // Pause left the menu with the write; focus goes to the row's Resume.
    await waitFor(() =>
      expect(within(rows[1]).getByRole("button", resume)).toHaveFocus(),
    );
    expect(calls).not.toContain(`PATCH /${other.id}/capture`);
  });

  it("resumes a paused account and hands focus to its menu", async () => {
    const paused = { ...live, captureEnabled: false };
    const calls = stubApi({ accounts: [paused] });
    const user = userEvent.setup();
    render();

    const row = await screen.findByTestId("telegram-business-connection");
    await user.click(
      await within(row).findByRole("button", {
        name: englishCopy["connectors.capture.resume"],
      }),
    );
    expect(
      await screen.findByText(englishCopy["connectors.capture.resumed"]),
    ).toBeVisible();
    expect(calls.bodies[`PATCH /${live.id}/capture`]).toEqual({
      enabled: true,
    });
    await waitFor(() =>
      expect(
        within(row).queryByRole("button", {
          name: englishCopy["connectors.capture.resume"],
        }),
      ).toBeNull(),
    );
    // Resume left with the write; focus follows Pause into the row's menu.
    await waitFor(() =>
      expect(
        within(row).getByRole("button", {
          name: englishCopy["table.rowActions"].replace(
            "{name}",
            "Jonas Weiss",
          ),
        }),
      ).toHaveFocus(),
    );
  });

  it("shows a refused capture change as a danger toast and keeps the row", async () => {
    const calls = stubApi({ accounts: [live], captureRefused: true });
    const user = userEvent.setup();
    render();

    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.capture.pause"));
    expect(await toastTone(refusal.detail)).toContain("toast-dot-danger");
    expect(calls).toContain(`PATCH /${live.id}/capture`);
    expect(
      screen.queryByText(englishCopy["connectors.capture.paused"]),
    ).toBeNull();
    const row = screen.getByTestId("telegram-business-connection");
    expect(
      within(row).queryByText(englishCopy["connectors.business.captureOff"]),
    ).toBeNull();
  });

  it("needs a reader team, then posts the approval with it and reloads the list", async () => {
    const calls = stubApi({ accounts: [pending] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    expect(within(dialog).getByText(/only the team you choose/)).toBeVisible();
    const confirm = within(dialog).getByRole("button", {
      name: englishCopy["connectors.tgbiz.approve"],
    });
    await user.click(confirm);
    await waitFor(() =>
      expect(within(dialog).getByRole("combobox")).toHaveAttribute(
        "aria-invalid",
        "true",
      ),
    );
    expect(calls.some((c) => c.endsWith("/approve"))).toBe(false);

    await user.click(within(dialog).getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Sales desk" }));
    await user.click(confirm);
    const key = `POST /telegram-business/${pending.id}/approve`;
    await waitFor(() => expect(calls).toContain(key));
    expect(calls.bodies[key]).toEqual({ readerTeamId: team.id });
    await waitFor(() =>
      expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(
        2,
      ),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  async function approveWithTeam(user: ReturnType<typeof userEvent.setup>) {
    const dialog = await openApprove(user);
    await user.click(within(dialog).getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Sales desk" }));
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    return dialog;
  }

  it("keeps an approval the server confirmed, and a newer pause, through a failed refresh", async () => {
    const opts: StubOpts = {
      accounts: [{ ...pending, captureEnabled: false }],
    };
    stubApi(opts);
    const user = userEvent.setup();
    render();
    const row = await screen.findByTestId("telegram-business-connection");
    opts.listRefused = true;
    await approveWithTeam(user);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByRole("alert")).toBeVisible();
    // The Approve button that opened the dialog is gone with the approval.
    expect(
      screen.getByText(englishCopy["connectors.channel.businessGroup"]),
    ).toHaveFocus();
    expect(
      within(row).queryByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    ).toBeNull();
    // The answer says capture on, but the list read since recorded a pause.
    expect(
      within(row).getByRole("button", {
        name: englishCopy["connectors.capture.resume"],
      }),
    ).toBeVisible();
  });

  it("starts the approval with the team the account's seat already has", async () => {
    const calls = stubApi({
      accounts: [{ ...pending, readerTeamId: otherTeam.id }],
    });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    expect(within(dialog).getByRole("combobox")).toHaveTextContent("Support");
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    const key = `POST /telegram-business/${pending.id}/approve`;
    await waitFor(() => expect(calls).toContain(key));
    expect(calls.bodies[key]).toEqual({ readerTeamId: otherTeam.id });
  });

  it("labels the team that read the account before, and says it keeps it", async () => {
    stubApi({ accounts: [{ ...pending, readerTeamId: otherTeam.id }] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    const picker = within(dialog).getByRole("combobox");
    const earlier = (
      key: "connectors.tgbiz.earlierTeam" | "connectors.tgbiz.earlierTeamKept",
    ) => englishCopy[key].replaceAll("{team}", otherTeam.name);
    expect(picker).toHaveAccessibleDescription(
      earlier("connectors.tgbiz.earlierTeam"),
    );
    await user.click(picker);
    await user.click(await screen.findByRole("option", { name: team.name }));
    expect(picker).toHaveAccessibleDescription(
      earlier("connectors.tgbiz.earlierTeamKept"),
    );
  });

  it("gives a first approval no earlier team", async () => {
    stubApi({ accounts: [pending] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    expect(
      within(dialog).getByRole("combobox"),
    ).not.toHaveAccessibleDescription();
  });

  it("says a first approval is held by the picked team, and follows the pick", async () => {
    stubApi({ accounts: [pending] });
    const user = userEvent.setup();
    render();
    const dialog = await openApprove(user);
    const picker = within(dialog).getByRole("combobox");
    const held = (name: string) =>
      `Held: only ${name} reads it. You can change who reads it later with Change who reads.`;
    await user.click(picker);
    await user.click(await screen.findByRole("option", { name: team.name }));
    expect(picker).toHaveAccessibleDescription(held(team.name));
    await user.click(picker);
    await user.click(
      await screen.findByRole("option", { name: otherTeam.name }),
    );
    expect(picker).toHaveAccessibleDescription(held(otherTeam.name));
  });

  it("names the team that already reads the account and picks it again", async () => {
    const calls = stubApi({ accounts: [pending], seatTeam: otherTeam.id });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        /^Support already reads this account, so the team is set back to it/,
      ),
    ).toBeVisible();
    expect(within(dialog).getByRole("combobox")).toHaveTextContent("Support");
    expect(within(dialog).getByRole("combobox")).toHaveAccessibleDescription(
      expect.stringContaining(
        englishCopy["connectors.tgbiz.earlierTeam"].replaceAll(
          "{team}",
          otherTeam.name,
        ),
      ),
    );
    expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(1);

    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.approve"],
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      calls.bodies[`POST /telegram-business/${pending.id}/approve`],
    ).toEqual({ readerTeamId: otherTeam.id });
  });

  it("says the owner switched the link off on a 409, takes Approve away through a failed refresh, and closes onto the group title", async () => {
    stubApi({ accounts: [pending], approveStatus: 409 });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.tgbiz.approveConflict"],
      ),
    ).toBeVisible();
    await waitFor(() =>
      expect(
        within(screen.getByTestId("telegram-business-connection")).queryByRole(
          "button",
          { name: englishCopy["connectors.tgbiz.approve"], hidden: true },
        ),
      ).toBeNull(),
    );
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["connectors.channel.businessGroup"]),
      ).toHaveFocus(),
    );
  });

  it("asks for a team when approving answers 422 reader_team_required", async () => {
    stubApi({ accounts: [pending], approveStatus: 422 });
    const user = userEvent.setup();
    render();
    const dialog = await approveWithTeam(user);
    expect(
      await within(dialog).findByText(
        englishCopy["connectors.tgbiz.readerTeamRequired"],
      ),
    ).toBeVisible();
  });

  it("shows each account's reader team and visibility", async () => {
    stubApi({
      accounts: [
        live,
        { ...live, id: "x2", ownerLabel: "Ada", mailVisibility: "shared" },
        {
          ...live,
          id: "x3",
          ownerLabel: "Own",
          readerTeamId: null,
          mailVisibility: "classified",
        },
      ],
    });
    const user = userEvent.setup();
    render();
    const rows = await screen.findAllByTestId("telegram-business-connection");
    expect(
      await within(rows[0]).findByText(/Read by Sales desk · Held/),
    ).toBeVisible();
    expect(
      within(rows[1]).getByText(/Read by Sales desk · Shared/),
    ).toBeVisible();
    expect(within(rows[2]).getByText(/each chat is held/)).toBeVisible();
    await openActions(user, "Own");
    await menuItem("connectors.capture.pause");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.tgbiz.changeReaders"],
      }),
    ).toBeNull();
  });

  async function openVisibility(user: ReturnType<typeof userEvent.setup>) {
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.tgbiz.changeReaders"));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("radio", { name: /Shared/ }));
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["connectors.tgbiz.visibilityConfirm"],
      }),
    );
    return dialog;
  }

  it("sends the visibility change with confirm and reloads the list", async () => {
    const calls = stubApi({ accounts: [live] });
    const user = userEvent.setup();
    render();
    await openVisibility(user);
    const key = `PATCH /telegram-business/${live.id}/visibility`;
    await waitFor(() => expect(calls).toContain(key));
    expect(calls.bodies[key]).toEqual({
      mail_visibility: "shared",
      confirm: true,
    });
    await waitFor(() =>
      expect(calls.filter((c) => c === "GET /telegram-business")).toHaveLength(
        2,
      ),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps a reader change the server confirmed, and only that, through a failed refresh", async () => {
    // The answer is the account as the server held it before another pause.
    const opts: StubOpts = { accounts: [{ ...live, captureEnabled: false }] };
    stubApi(opts);
    const user = userEvent.setup();
    render();
    const row = await screen.findByTestId("telegram-business-connection");
    await within(row).findByText(/Read by Sales desk · Held/);
    opts.listRefused = true;
    await openVisibility(user);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(within(row).getByText(/Read by Sales desk · Shared/)).toBeVisible();
    expect(
      within(row).getByRole("button", {
        name: englishCopy["connectors.capture.resume"],
      }),
    ).toBeVisible();
  });

  it("shows the refusal when the company has not opted in to shared", async () => {
    stubApi({
      accounts: [live],
      visibilityStatus: 422,
      visibilityDetail:
        "Shared mail visibility is not enabled for this company.",
    });
    const user = userEvent.setup();
    render();
    const dialog = await openVisibility(user);
    expect(
      await within(dialog).findByText(/not enabled for this company/),
    ).toBeVisible();
  });

  it("confirms before disconnecting and sends the delete", async () => {
    const calls = stubApi({ accounts: [live] });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await user.click(await menuItem("connectors.disconnect"));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(/stops capturing from this account/),
    ).toBeVisible();
    expect(calls.some((c) => c.startsWith("DELETE"))).toBe(false);

    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect" }),
    );
    await waitFor(() =>
      expect(calls).toContain(`DELETE /telegram-business/${live.id}`),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("offers no Disconnect to a reader without the delete grant", async () => {
    stubApi({
      accounts: [live],
      me: meFixture({ allow: { channel_connection: ["read", "update"] } }),
    });
    const user = userEvent.setup();
    render();
    await openActions(user, "Jonas Weiss");
    await menuItem("connectors.tgbiz.changeReaders");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["connectors.disconnect"],
      }),
    ).toBeNull();
  });
});
