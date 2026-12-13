/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub, jsonResponse } from "../../testing/story-utils";
import { BotConnectForm } from "./telegram-connect-form";

// The inline Telegram connect form (Task 17, design §9.1/§9.2): the one
// messaging-channel bot connects for the whole workspace through the same
// "paste a credential, submit" shape imap-connect-form.tsx established, but
// stays editable in place afterwards — a token replacement goes through
// PATCH, never a disconnect-reconnect cycle.

type ChannelConnection = components["schemas"]["ChannelConnection"];

const pendingConnection: ChannelConnection = {
  id: "018f3a1b-0000-7000-8000-0000000000d1",
  provider: "telegram",
  channelId: "555000111",
  channelLabel: "acme_sales_bot",
  status: "pending_approval",
  version: 1,
};

const connectedConnection: ChannelConnection = {
  ...pendingConnection,
  status: "connected",
};

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const wrap = (node: ReactNode) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{node}</LocaleProvider>
    </QueryClientProvider>
  );
  const view = rtlRender(wrap(ui));
  // The form is mounted once for the life of the Settings card and driven by
  // its `open` prop, so re-opening it is a rerender, never a fresh mount.
  return {
    ...view,
    client,
    rerender: (node: ReactNode) => view.rerender(wrap(node)),
  };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("BotConnectForm", () => {
  it("submits the bot token and shows the resolved bot username", async () => {
    const calls: { url: string; body: unknown }[] = [];
    installFetchStub({
      "POST /channel-connections": (body) => {
        calls.push({ url: "POST /channel-connections", body });
        return jsonResponse(connectedConnection, 201);
      },
    });
    const onConnected = vi.fn();
    render(
      <BotConnectForm open onClose={() => {}} onConnected={onConnected} />,
    );
    await userEvent.type(
      screen.getByLabelText("Bot token *"),
      "555000111:AAG-fake-bot-father-token",
    );
    await userEvent.click(screen.getByRole("button", { name: "Connect" }));
    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0].body).toEqual({
      provider: "telegram",
      botToken: "555000111:AAG-fake-bot-father-token",
    });
    expect(await screen.findByText(/@acme_sales_bot/)).toBeInTheDocument();
    // The success view is the server's own confirmation, not a claim made
    // ahead of it — onConnected only fires once that confirmation renders.
    expect(onConnected).not.toHaveBeenCalled();
  });

  it("counts closing the confirmation as leaving it connected", async () => {
    installFetchStub({
      "POST /channel-connections": () => jsonResponse(connectedConnection, 201),
    });
    const user = userEvent.setup();
    const onConnected = vi.fn();
    const onClose = vi.fn();
    render(<BotConnectForm open onClose={onClose} onConnected={onConnected} />);
    await user.type(screen.getByLabelText("Bot token *"), "555000111:AAG-x");
    await user.click(screen.getByRole("button", { name: "Connect" }));
    await screen.findByText(/@acme_sales_bot/);
    await user.keyboard("{Escape}");
    expect(onConnected).toHaveBeenCalledOnce();
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("shows the shape of a BotFather token under the token field", () => {
    render(<BotConnectForm open onClose={() => {}} onConnected={() => {}} />);
    expect(screen.getByLabelText("Bot token *")).toHaveAccessibleDescription(
      expect.stringContaining("like 123456789:AA."),
    );
  });

  it("sends a Dispact bot with its chat address, and holds it until both are set", async () => {
    const calls: unknown[] = [];
    installFetchStub({
      "POST /channel-connections": (body) => {
        calls.push(body);
        return jsonResponse(
          {
            ...connectedConnection,
            provider: "dispact",
            channelLabel: "margince",
            address: "https://chat.example.com",
          },
          201,
        );
      },
    });
    const user = userEvent.setup();
    render(<BotConnectForm provider="dispact" open onClose={() => {}} />);
    expect(screen.getByText(/starts with gwapp_/)).toBeInTheDocument();
    await user.type(screen.getByLabelText("Bot token *"), "gwapp_fake");
    const submit = screen.getByRole("button", { name: "Connect" });
    await user.click(submit);
    expect(screen.getByText("Chat address is required.")).toBeVisible();
    expect(screen.getByLabelText("Chat address *")).toHaveFocus();
    expect(calls).toHaveLength(0);
    await user.type(
      screen.getByLabelText("Chat address *"),
      "https://chat.example.com",
    );
    await user.click(submit);
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toEqual({
      provider: "dispact",
      botToken: "gwapp_fake",
      address: "https://chat.example.com",
    });
    expect(await screen.findByText(/@margince/)).toBeInTheDocument();
  });

  it("replaces a Dispact token without asking for the address again", async () => {
    installFetchStub({});
    render(
      <BotConnectForm
        provider="dispact"
        open
        onClose={() => {}}
        connection={{ ...connectedConnection, provider: "dispact" }}
      />,
    );
    expect(screen.getByLabelText("Bot token *")).toBeInTheDocument();
    expect(screen.queryByLabelText("Chat address *")).toBeNull();
  });

  it("sends a Dispact events secret only when one is typed, and never for Telegram", async () => {
    const calls: unknown[] = [];
    installFetchStub({
      "POST /channel-connections": (body) => {
        calls.push(body);
        return jsonResponse(
          { ...connectedConnection, provider: "dispact" },
          201,
        );
      },
    });
    const user = userEvent.setup();
    const { rerender } = render(<BotConnectForm open onClose={() => {}} />);
    expect(
      screen.queryByLabelText(englishCopy["connectors.bot.eventsSecret"]),
    ).toBeNull();
    rerender(<BotConnectForm provider="dispact" open onClose={() => {}} />);
    expect(
      screen.getByText(/checks every channel each minute/),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText("Bot token *"), "gwapp_fake");
    await user.type(
      screen.getByLabelText("Chat address *"),
      "https://chat.example.com",
    );
    await user.type(
      screen.getByLabelText(englishCopy["connectors.bot.eventsSecret"]),
      "whsec_c2VjcmV0",
    );
    await user.click(screen.getByRole("button", { name: "Connect" }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toEqual({
      provider: "dispact",
      botToken: "gwapp_fake",
      address: "https://chat.example.com",
      eventsSecret: "whsec_c2VjcmV0",
    });
  });

  it("keeps the saved events secret when a Dispact token is replaced without one", async () => {
    const calls: unknown[] = [];
    const dispact: ChannelConnection = {
      ...connectedConnection,
      provider: "dispact",
      eventsSecretSet: true,
    };
    installFetchStub({
      "PATCH /channel-connections/018f3a1b-0000-7000-8000-0000000000d1": (
        body,
      ) => {
        calls.push(body);
        return jsonResponse(dispact);
      },
    });
    const user = userEvent.setup();
    render(
      <BotConnectForm
        provider="dispact"
        open
        onClose={() => {}}
        connection={dispact}
      />,
    );
    expect(screen.getByText(/keep the events secret/)).toBeInTheDocument();
    await user.type(screen.getByLabelText("Bot token *"), "gwapp_rotated");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["connectors.telegramReplaceCta"],
      }),
    );
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0]).toEqual({ botToken: "gwapp_rotated" });
  });

  it("warns that a token for another Telegram bot unlinks its linked accounts", () => {
    installFetchStub({});
    const view = render(
      <BotConnectForm
        open
        onClose={() => {}}
        connection={connectedConnection}
      />,
    );
    expect(
      screen.getByText(englishCopy["connectors.telegramReplaceUnlinks"]),
    ).toBeVisible();
    view.rerender(<BotConnectForm open onClose={() => {}} />);
    expect(
      screen.queryByText(englishCopy["connectors.telegramReplaceUnlinks"]),
    ).toBeNull();
  });

  it("gives a Dispact token replacement no linked-accounts warning", () => {
    installFetchStub({});
    render(
      <BotConnectForm
        provider="dispact"
        open
        onClose={() => {}}
        connection={{ ...connectedConnection, provider: "dispact" }}
      />,
    );
    expect(screen.getByLabelText("Bot token *")).toBeInTheDocument();
    expect(
      screen.queryByText(englishCopy["connectors.telegramReplaceUnlinks"]),
    ).toBeNull();
  });

  it("renders a pending connection as pending, never as connected", async () => {
    installFetchStub({});
    render(
      <BotConnectForm open onClose={() => {}} connection={pendingConnection} />,
    );
    expect(await screen.findByText(/Pending/)).toBeInTheDocument();
    expect(screen.queryByText("Capturing")).not.toBeInTheDocument();
  });

  it("allows replacing the token without disconnecting", async () => {
    const calls: { url: string; body: unknown }[] = [];
    installFetchStub({
      "PATCH /channel-connections/018f3a1b-0000-7000-8000-0000000000d1": (
        body,
      ) => {
        calls.push({
          url: "PATCH /channel-connections/018f3a1b-0000-7000-8000-0000000000d1",
          body,
        });
        return jsonResponse({
          ...connectedConnection,
          version: 2,
        });
      },
    });
    render(
      <BotConnectForm
        open
        onClose={() => {}}
        connection={connectedConnection}
      />,
    );
    await userEvent.type(
      screen.getByLabelText("Bot token *"),
      "555000111:BBH-rotated-token",
    );
    await userEvent.click(
      screen.getByRole("button", {
        name: englishCopy["connectors.telegramReplaceCta"],
      }),
    );
    await waitFor(() => expect(calls.length).toBe(1));
    // Replacing the token is a PATCH against the existing connection id —
    // never a DELETE followed by a fresh POST.
    expect(calls[0].body).toEqual({ botToken: "555000111:BBH-rotated-token" });
    expect(await screen.findByText(/@acme_sales_bot/)).toBeInTheDocument();
  });

  it("asks the setup check again for the bot whose token was replaced", async () => {
    installFetchStub({
      "PATCH /channel-connections/018f3a1b-0000-7000-8000-0000000000d1": () =>
        jsonResponse({ ...connectedConnection, version: 2 }),
    });
    const { client } = render(
      <BotConnectForm
        open
        onClose={() => {}}
        connection={connectedConnection}
      />,
    );
    const setupKey = ["telegram-setup", connectedConnection.id];
    const otherKey = ["telegram-setup", "another-bot"];
    client.setQueryData(setupKey, { tokenAccepted: false });
    client.setQueryData(otherKey, { tokenAccepted: false });
    await userEvent.type(
      screen.getByLabelText("Bot token *"),
      "555000111:BBH-rotated-token",
    );
    await userEvent.click(
      screen.getByRole("button", {
        name: englishCopy["connectors.telegramReplaceCta"],
      }),
    );
    await waitFor(() =>
      expect(client.getQueryState(setupKey)?.isInvalidated).toBe(true),
    );
    expect(client.getQueryState(otherKey)?.isInvalidated).toBe(false);
  });

  it("asks for a token again when reopened after a successful connect", async () => {
    installFetchStub({
      "POST /channel-connections": () => jsonResponse(connectedConnection, 201),
    });
    const { rerender } = render(<BotConnectForm open onClose={() => {}} />);
    await userEvent.type(
      screen.getByLabelText("Bot token *"),
      "555000111:AAG-fake-bot-father-token",
    );
    await userEvent.click(screen.getByRole("button", { name: "Connect" }));
    expect(await screen.findByText(/@acme_sales_bot/)).toBeInTheDocument();

    rerender(<BotConnectForm open={false} onClose={() => {}} />);
    rerender(<BotConnectForm open onClose={() => {}} />);

    // Rotating the token is the next thing this form is for, and a stale
    // success view offers only a Done button — no way back to the field
    // short of reloading the page.
    expect(await screen.findByLabelText("Bot token *")).toBeInTheDocument();
    expect(screen.queryByText(/@acme_sales_bot/)).not.toBeInTheDocument();
  });

  // A 409 has two causes and they call for different things — disconnect the
  // bot this workspace already has, or pick a different bot. Flattened into one
  // generic "could not connect", an admin is left hunting for a binding of a bot
  // they have never used, so the code's own reason shows in the reader's language.
  it("surfaces the workspace-already-bound refusal with its reason", async () => {
    installFetchStub({
      "POST /channel-connections": () =>
        jsonResponse(
          {
            code: "channel_workspace_already_bound",
            detail:
              "Another bot is already connected to this workspace. Disconnect it first, or replace its token to point it at a different bot.",
          },
          409,
        ),
    });
    render(<BotConnectForm open onClose={() => {}} />);
    await userEvent.type(
      screen.getByLabelText("Bot token *"),
      "555000111:AAG-fake-bot-father-token",
    );
    await userEvent.click(screen.getByRole("button", { name: "Connect" }));
    expect(
      await screen.findByText(
        englishCopy["connectors.problem.botAlreadyConnected"],
      ),
    ).toBeInTheDocument();
    // The token is never retained after a failed submit.
    expect(screen.getByLabelText("Bot token *")).toHaveValue("");
  });
});
