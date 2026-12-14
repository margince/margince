/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en, type MessageKey } from "../../i18n/en";
import {
  TelegramSetupDialog,
  telegramSetupSteps,
} from "./connectors.telegramsetup";

type TelegramBotSetup = components["schemas"]["TelegramBotSetup"];

const healthy: TelegramBotSetup = {
  tokenAccepted: true,
  botUsername: "acme_bot",
  businessMode: true,
  webhookRegistered: false,
  pendingUpdates: 0,
};

describe("the Telegram setup steps", () => {
  it("are all done for a bot that polls in Business Mode", () => {
    const steps = telegramSetupSteps(healthy);
    expect(steps.map((step) => [step.id, step.state])).toEqual([
      ["token", "done"],
      ["webhook", "done"],
      ["backlog", "done"],
      ["business", "done"],
    ]);
    expect(steps.every((step) => step.help === undefined)).toBe(true);
  });

  it("stop at the token when Telegram refuses it", () => {
    expect(telegramSetupSteps({ tokenAccepted: false })).toEqual([
      {
        id: "token",
        state: "current",
        title: "connectors.telegramSetup.tokenRefused",
        help: "connectors.telegramSetup.tokenRefusedHelp",
      },
    ]);
  });

  it("name what to fix: a webhook, a backlog and Business Mode off", () => {
    const steps = telegramSetupSteps({
      ...healthy,
      businessMode: false,
      webhookRegistered: true,
      pendingUpdates: 12,
    });
    expect(steps.map((step) => [step.id, step.state, step.help])).toEqual([
      ["token", "done", undefined],
      ["webhook", "current", "connectors.telegramSetup.webhookSetHelp"],
      ["backlog", "open", "connectors.telegramSetup.backlogHelp"],
      ["business", "open", "connectors.telegramSetup.businessOffHelp"],
    ]);
    expect(steps[2].counted).toEqual({
      base: "connectors.telegramSetup.backlog",
      count: 12,
    });
  });

  it("make the backlog current once the webhook is clear", () => {
    const steps = telegramSetupSteps({ ...healthy, pendingUpdates: 3 });
    expect(steps.map((step) => [step.id, step.state])).toEqual([
      ["token", "done"],
      ["webhook", "done"],
      ["backlog", "current"],
      ["business", "done"],
    ]);
  });

  it("lead with the row's reason for a parked bot, whose answers look clean", () => {
    const steps = telegramSetupSteps(
      { ...healthy, businessMode: false },
      "connectors.telegramRivalReason",
    );
    expect(steps[0]).toEqual({
      id: "stopped",
      state: "current",
      title: "addChannel.account.botStopped",
      help: "connectors.telegramRivalReason",
    });
    expect(steps.slice(1).map((step) => [step.id, step.state])).toEqual([
      ["token", "done"],
      ["webhook", "done"],
      ["backlog", "done"],
      ["business", "open"],
    ]);
  });

  it("keep the refused token as the one answer, whatever the row says", () => {
    expect(
      telegramSetupSteps(
        { tokenAccepted: false },
        "connectors.telegramTokenReason",
      ).map((step) => step.id),
    ).toEqual(["token"]);
  });

  it("never make Business Mode current, as only business accounts need it", () => {
    const steps = telegramSetupSteps({ ...healthy, businessMode: false });
    expect(steps.map((step) => [step.id, step.state])).toEqual([
      ["token", "done"],
      ["webhook", "done"],
      ["backlog", "done"],
      ["business", "open"],
    ]);
  });
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function renderDialog(
  answers: Array<Response | Promise<Response>>,
  stopReason?: MessageKey,
  onClose: () => void = () => undefined,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  const fetchMock = vi.fn(async (request: Request) => {
    if (!new URL(request.url).pathname.endsWith("/setup")) {
      throw new Error(`unstubbed: ${request.method} ${request.url}`);
    }
    const next = answers.shift();
    if (!next) throw new Error("no answer left for the setup check");
    return next;
  });
  vi.stubGlobal("fetch", fetchMock);
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <TelegramSetupDialog
          connectionId="018f3a1b-0000-7000-8000-0000000000f1"
          username="acme_bot"
          stopReason={stopReason}
          onClose={onClose}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return fetchMock;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Telegram setup dialog", () => {
  it("opens as every Check setup does: what it changes, then its corner close", async () => {
    const onClose = vi.fn();
    renderDialog([jsonResponse(healthy)], undefined, onClose);

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(en["connectors.telegramSetup.changesNothing"]),
    ).toBeVisible();
    const closes = within(dialog).getAllByRole("button", {
      name: en["common.close"],
    });
    expect(closes).toHaveLength(1);
    await userEvent.setup().click(closes[0]);
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("counts the updates that wait at Telegram", async () => {
    renderDialog([jsonResponse({ ...healthy, pendingUpdates: 1 })]);

    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(
        en["connectors.telegramSetup.backlog_one"].replace("{count}", "1"),
      ),
    ).toBeVisible();
    expect(
      within(dialog).getByText(en["connectors.telegramSetup.backlogHelp"]),
    ).toBeVisible();
  });

  it("says a refused token and its remedy", async () => {
    renderDialog([jsonResponse({ tokenAccepted: false })]);

    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(
        en["connectors.telegramSetup.tokenRefused"],
      ),
    ).toBeVisible();
    expect(
      within(dialog).queryByText(en["connectors.telegramSetup.businessOn"]),
    ).toBeNull();
  });

  it("names another program that reads the bot first, with its remedy", async () => {
    renderDialog([jsonResponse(healthy)], "connectors.telegramRivalReason");

    const dialog = await screen.findByRole("dialog");
    const stopped = await within(dialog).findByText(
      en["addChannel.account.botStopped"].replace("{username}", "acme_bot"),
    );
    expect(stopped.closest("li")).toHaveAttribute("aria-current", "step");
    expect(
      within(dialog).getByText(en["connectors.telegramRivalReason"]),
    ).toBeVisible();
    expect(within(dialog).getAllByRole("listitem")[0]).toBe(
      stopped.closest("li"),
    );
  });

  it("shows a running bot's answers alone", async () => {
    renderDialog([jsonResponse(healthy)]);

    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByText(en["connectors.telegramSetup.businessOn"]);
    expect(within(dialog).getAllByRole("listitem")).toHaveLength(4);
    expect(
      within(dialog).queryByText(en["connectors.telegramRivalReason"]),
    ).toBeNull();
  });

  it("reads the bots again once Telegram has answered, as the answer may end a refusal", async () => {
    let answer: (response: Response) => void = () => undefined;
    const asked = new Promise<Response>((resolve) => {
      answer = resolve;
    });
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    renderDialog([asked], undefined, undefined, client);

    const dialog = await screen.findByRole("dialog");
    expect(invalidate).not.toHaveBeenCalled();
    answer(jsonResponse(healthy));
    expect(
      await within(dialog).findByText(
        en["connectors.telegramSetup.businessOn"],
      ),
    ).toBeVisible();
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: ["channel-connections"],
    });
  });

  it("shows a failed check, and Check again asks Telegram once more", async () => {
    const user = userEvent.setup();
    const fetchMock = renderDialog([
      jsonResponse(
        {
          code: "channel_provider_unreachable",
          detail: "The messaging provider could not be reached.",
        },
        502,
      ),
      jsonResponse(healthy),
    ]);

    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByRole("alert")).toBeVisible();
    await user.click(
      within(dialog).getByRole("button", {
        name: en["connectors.check.again"],
      }),
    );
    expect(
      await within(dialog).findByText(
        en["connectors.telegramSetup.businessOn"],
      ),
    ).toBeVisible();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});
