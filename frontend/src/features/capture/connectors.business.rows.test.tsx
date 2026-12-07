/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ProviderRow } from "../../design-system/providerrow";
import { en } from "../../i18n/en";
import { mount, team } from "./connectors.business.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const number = {
  id: "wa-demo",
  displayPhoneNumber: "+49 170 1234567",
  status: "connected",
  readerTeamId: team.id,
  mailVisibility: "held",
};
const actions = "Actions for +49 170 1234567";

// Fixed instants long past, so the lag check reads the same on any later clock.
const RECEIVED = "2026-11-01T10:00:00Z";
const FILED_AFTER = "2026-11-01T10:00:05Z";
const FILED_BEFORE = "2026-11-01T09:00:00Z";

async function rowReason() {
  const name = await screen.findByRole("heading", {
    name: number.displayPhoneNumber,
  });
  const row = name.closest(".provider-row");
  if (!(row instanceof HTMLElement)) throw new Error("no row around the name");
  return row.querySelector(".provider-row-reason")?.textContent ?? "";
}

function badge(label: string) {
  return screen.getByText(label).closest(".badge");
}

function menuVerbs() {
  const items = document.querySelector(".overflow-menu-items");
  if (!(items instanceof HTMLElement)) throw new Error("the menu is closed");
  return within(items)
    .getAllByRole("button")
    .map((verb) => verb.textContent);
}

describe("an account's reason line and status", () => {
  it("offers the test hint and waits for a first message before one arrived", async () => {
    mount("whatsapp", { accounts: [number] });
    expect(await rowReason()).toBe(en["connectors.business.testSetup"]);
    expect(badge("Waiting for first message")).not.toHaveClass("badge-success");
  });

  it("says Capturing and when the last message came, without the test hint or the filed time", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, lastReceivedAt: RECEIVED, lastProcessedAt: FILED_AFTER },
      ],
    });
    const reason = await rowReason();
    expect(reason).toMatch(/^Last message \S/);
    expect(reason).not.toContain(en["connectors.business.testSetup"]);
    expect(reason).not.toContain("Last filed");
    expect(badge("Capturing")).toHaveClass("badge-success");
  });

  it("adds the filed time while filing lags, after the explanation and a space", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, lastReceivedAt: RECEIVED, lastProcessedAt: FILED_BEFORE },
      ],
    });
    const [explanation, times] = splitAfter(
      await rowReason(),
      en["connectors.business.delayedHelp"],
    );
    expect(explanation).toBe(en["connectors.business.delayedHelp"]);
    expect(times).toMatch(/^ Last message .+ · Last filed .+$/);
  });

  it("says Paused while capture is off", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, captureEnabled: false, lastReceivedAt: RECEIVED },
      ],
    });
    expect(await screen.findByText("Paused")).toBeVisible();
    const [explanation, times] = splitAfter(
      await rowReason(),
      en["connectors.business.captureOffReason"],
    );
    expect(explanation).toBe(en["connectors.business.captureOffReason"]);
    expect(times).toMatch(/^ Last message \S/);
  });
});

// The reason line cut where its leading sentence should end.
function splitAfter(line: string, lead: string): [string, string] {
  return [line.slice(0, lead.length), line.slice(lead.length)];
}

describe("an account's verbs", () => {
  it("puts Replace credentials on the row once access expired", async () => {
    mount("whatsapp", { accounts: [{ ...number, status: "reauth_required" }] });
    const replace = await screen.findByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    });
    expect(replace).toBeVisible();
    expect(replace.closest(".overflow-menu-items")).toBeNull();
  });

  it("keeps Resume capture in the menu of a paused account whose deliveries are refused", async () => {
    const writes = mount("whatsapp", {
      accounts: [
        {
          ...number,
          captureEnabled: false,
          refusedDeliveries: 2,
          refusedSince: RECEIVED,
        },
      ],
    });
    const user = userEvent.setup();
    expect(
      await screen.findByRole("button", {
        name: en["connectors.business.replaceCredentials"],
      }),
    ).toBeVisible();
    await user.click(screen.getByRole("button", { name: actions }));
    expect(menuVerbs()).not.toContain(
      en["connectors.business.replaceCredentials"],
    );
    await user.click(
      screen.getByRole("button", { name: en["connectors.capture.resume"] }),
    );
    await waitFor(() => expect([...writes]).toEqual([{ enabled: true }]));
  });

  it("offers no retry for an account without failed work", async () => {
    mount("whatsapp", { accounts: [number] });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: actions }));
    expect(menuVerbs()).not.toContain(en["connectors.business.retryEvents"]);
  });

  it("orders the menu with Disconnect last", async () => {
    mount("whatsapp", {
      accounts: [{ ...number, lastErrorClass: "retained_events" }],
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: actions }));
    expect(menuVerbs()).toEqual([
      en["connectors.tgbiz.changeReaders"],
      en["connectors.business.replaceCredentials"],
      en["connectors.capture.pause"],
      en["connectors.whatsapp.checkSetup"],
      en["connectors.business.setup"],
      en["connectors.business.retryEvents"],
      en["connectors.disconnect"],
    ]);
  });
});

describe("the card's list", () => {
  it("keeps the Set up row through a failed refresh after an empty answer", async () => {
    const options: Parameters<typeof mount>[1] = {};
    const { client } = mount("whatsapp", options);
    const setUp = await screen.findByRole("button", {
      name: "Set up WhatsApp number",
    });
    options.listRefused = true;
    await act(() => client.refetchQueries({ type: "active" }));
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(setUp).toBeInTheDocument();
  });

  it("draws the rows the page passes in inside the accounts' list", async () => {
    mount("whatsapp", {
      accounts: [number],
      children: <ProviderRow mark={null} name="Meta app" />,
    });
    const account = await screen.findByRole("heading", {
      name: number.displayPhoneNumber,
    });
    const passed = screen.getByRole("heading", { name: "Meta app" });
    expect(passed.closest(".provider-list")).toBe(
      account.closest(".provider-list"),
    );
  });
});

describe("focus after a disconnect", () => {
  const zaloOA = {
    id: "oa-live",
    oaId: "2958193800373016066",
    displayName: "Shop",
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  const cases = [
    ["whatsapp", number, number.displayPhoneNumber, "WhatsApp Business"],
    ["zalo-oa", zaloOA, "Shop", "Zalo Official Account"],
  ] as const;

  it.each(cases)(
    "lands on the %s card's title once the account is gone",
    async (provider, account, name, title) => {
      const options: Parameters<typeof mount>[1] = { accounts: [account] };
      const writes = mount(provider, options);
      const user = userEvent.setup();
      await user.click(
        await screen.findByRole("button", { name: `Actions for ${name}` }),
      );
      await user.click(
        screen.getByRole("button", { name: en["connectors.disconnect"] }),
      );
      const dialog = await screen.findByRole("dialog");
      // The server forgets the account, so the reload takes its row and menu.
      options.accounts = [];
      await user.click(
        within(dialog).getByRole("button", {
          name: en["connectors.disconnect"],
        }),
      );
      await waitFor(() => expect(writes).toHaveLength(1));
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      await waitFor(() =>
        expect(screen.getByRole("heading", { name: title })).toHaveFocus(),
      );
    },
  );

  it.each(cases)(
    "goes back to the %s row's menu on Cancel",
    async (provider, account, name) => {
      mount(provider, { accounts: [account] });
      const user = userEvent.setup();
      const menu = await screen.findByRole("button", {
        name: `Actions for ${name}`,
      });
      await user.click(menu);
      await user.click(
        screen.getByRole("button", { name: en["connectors.disconnect"] }),
      );
      const dialog = await screen.findByRole("dialog");
      await user.click(
        within(dialog).getByRole("button", { name: en["create.cancel"] }),
      );
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      await waitFor(() => expect(menu).toHaveFocus());
    },
  );
});
