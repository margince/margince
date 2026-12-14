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
function rowActions(name: string) {
  return en["table.rowActions"].replace("{name}", name);
}
const actions = rowActions(number.displayPhoneNumber);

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

// The reason's lines: why the row needs someone, then its times.
async function rowReasonLines() {
  const name = await screen.findByRole("heading", {
    name: number.displayPhoneNumber,
  });
  const reason = name
    .closest(".provider-row")
    ?.querySelector(".provider-row-reason");
  return Array.from(reason?.childNodes ?? [])
    .filter((node) => node.nodeName !== "BR")
    .map((node) => node.textContent ?? "");
}

function badge(label: string) {
  return screen.getByText(label).closest(".badge");
}

// A dated line's words before its date, as the row prints them.
function dated(key: "lastReceived" | "lastProcessed") {
  return en[`connectors.business.${key}`].replace(" {date}", "");
}

function menuVerbs() {
  const items = document.querySelector(".overflow-menu-items:not([hidden])");
  if (!(items instanceof HTMLElement)) throw new Error("the menu is closed");
  return within(items)
    .getAllByRole("button")
    .map((verb) => verb.textContent);
}

describe("an account's reason line and status", () => {
  it("offers the test hint and waits for a first message before one arrived", async () => {
    mount("whatsapp", { accounts: [number] });
    // The handling line follows once the plan is read, so wait for it.
    await waitFor(async () =>
      expect(await rowReasonLines()).toEqual([
        en["connectors.business.testSetup"],
        en["chatplan.gapNone"],
      ]),
    );
    expect(badge(en["connectors.business.awaiting"])).not.toHaveClass(
      "badge-success",
    );
  });

  it("says Capturing and when the last message came, without the test hint or the filed time", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, lastReceivedAt: RECEIVED, lastProcessedAt: FILED_AFTER },
      ],
    });
    const reason = await rowReason();
    expect(reason.startsWith(`${dated("lastReceived")} `)).toBe(true);
    expect(reason).not.toContain(en["connectors.business.testSetup"]);
    expect(reason).not.toContain(dated("lastProcessed"));
    expect(badge(en["connectors.business.receiving"])).toHaveClass(
      "badge-success",
    );
  });

  it("adds the filed time while filing lags, on a line under the explanation", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, lastReceivedAt: RECEIVED, lastProcessedAt: FILED_BEFORE },
      ],
    });
    const [explanation, times] = await rowReasonLines();
    expect(explanation).toBe(en["connectors.business.delayedHelp"]);
    const [received, filed] = times.split(" · ");
    expect(received.startsWith(`${dated("lastReceived")} `)).toBe(true);
    expect(filed.startsWith(`${dated("lastProcessed")} `)).toBe(true);
  });

  it("says Paused while capture is off", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, captureEnabled: false, lastReceivedAt: RECEIVED },
      ],
    });
    expect(
      await screen.findByText(en["connectors.business.captureOff"]),
    ).toBeVisible();
    const [explanation, times] = await rowReasonLines();
    expect(explanation).toBe(en["connectors.business.captureOffReason"]);
    expect(times.startsWith(`${dated("lastReceived")} `)).toBe(true);
  });
});

describe("an account whose files failed to download", () => {
  const CONTACT = "018f3a1b-0000-7000-8000-0000000000c1";
  const lost = {
    ...number,
    failedMediaDownloads: 2,
    failedMediaSince: RECEIVED,
    lastFailedMediaActivityId: "018f3a1b-0000-7000-8000-0000000000a1",
  };
  function note() {
    return screen.findByText(/2 files in messages could not be downloaded/);
  }

  it("counts the lost files under the row and links the latest message's record", async () => {
    mount("whatsapp", {
      accounts: [lost],
      message: { links: [{ entity_type: "contact", entity_id: CONTACT }] },
    });
    const sentence = await note();
    const record = await within(sentence).findByRole("link", {
      name: /Linh Tran/,
    });
    expect(record).toHaveAttribute("href", expect.stringContaining(CONTACT));
    expect(sentence).toHaveTextContent(
      en["connectors.business.mediaFailedLatest"],
    );
  });

  it("shows the count without a link when the reader may not read the message", async () => {
    mount("whatsapp", { accounts: [lost] });
    const sentence = await note();
    await waitFor(() =>
      expect(within(sentence).queryByRole("link")).toBeNull(),
    );
    expect(sentence).not.toHaveTextContent(
      en["connectors.business.mediaFailedLatest"],
    );
  });

  it("says nothing once every file was kept", async () => {
    mount("whatsapp", { accounts: [{ ...number, failedMediaDownloads: 0 }] });
    await screen.findByRole("heading", { name: number.displayPhoneNumber });
    expect(screen.queryByText(/could not be downloaded/)).toBeNull();
  });
});

describe("an account's verbs", () => {
  it("puts Replace credentials on the row once access expired", async () => {
    mount("whatsapp", { accounts: [{ ...number, status: "reauth_required" }] });
    const replace = await screen.findByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    });
    expect(replace).toBeVisible();
    expect(replace.closest(".overflow-menu-items")).toBeNull();
  });

  it("puts Replace credentials on the row once the provider refused them", async () => {
    mount("whatsapp", {
      accounts: [{ ...number, lastErrorClass: "auth", failedEvents: false }],
    });
    const replace = await screen.findByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    });
    expect(replace.closest(".overflow-menu-items")).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: en["connectors.business.retryEvents"],
      }),
    ).toBeNull();
  });

  it("makes primary the first Replace credentials the reader can press", async () => {
    const stopped = {
      ...number,
      id: "wa-stopped",
      displayPhoneNumber: "+49 170 7654321",
      status: "error",
      refusedDeliveries: 2,
      refusedSince: RECEIVED,
    };
    mount("whatsapp", {
      accounts: [stopped, { ...number, status: "reauth_required" }],
    });
    const replace = await screen.findAllByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    });
    expect(replace).toHaveLength(1);
    expect(replace[0]).toHaveClass("btn-primary");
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

  it("moves focus to the row's menu once Resume capture lands", async () => {
    const options: Parameters<typeof mount>[1] = {
      accounts: [{ ...number, captureEnabled: false }],
    };
    mount("whatsapp", options);
    const user = userEvent.setup();
    const resume = await screen.findByRole("button", {
      name: en["connectors.capture.resume"],
    });
    // The server turns capture back on, so the reload draws Pause in the menu.
    options.accounts = [number];
    await user.click(resume);
    await waitFor(() => expect(resume).not.toBeInTheDocument());
    await waitFor(() =>
      expect(screen.getByRole("button", { name: actions })).toHaveFocus(),
    );
  });

  it("moves focus to the row's Resume once Pause capture lands", async () => {
    const options: Parameters<typeof mount>[1] = { accounts: [number] };
    mount("whatsapp", options);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: actions }));
    // The server turns capture off, so the reload draws Resume on the row.
    options.accounts = [{ ...number, captureEnabled: false }];
    await user.click(
      screen.getByRole("button", { name: en["connectors.capture.pause"] }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: en["connectors.capture.resume"] }),
      ).toHaveFocus(),
    );
  });

  // Retry is offered for work that ran out of its retries, and only while
  // the account captures.
  it("offers retry only on a capturing account that reports failed work", async () => {
    const failed = {
      ...number,
      lastErrorClass: "retained_events",
      failedEvents: true,
    };
    mount("whatsapp", {
      accounts: [
        failed,
        {
          ...number,
          id: "wa-clean",
          displayPhoneNumber: "+49 170 1111111",
        },
        {
          ...failed,
          id: "wa-off",
          displayPhoneNumber: "+49 170 7654321",
          captureEnabled: false,
        },
      ],
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: actions }));
    expect(menuVerbs()).toContain(en["connectors.business.retryEvents"]);
    for (const phone of ["+49 170 1111111", "+49 170 7654321"]) {
      await user.keyboard("{Escape}");
      await user.click(screen.getByRole("button", { name: rowActions(phone) }));
      expect(menuVerbs()).not.toContain(en["connectors.business.retryEvents"]);
    }
  });

  it("orders the menu with Disconnect last", async () => {
    mount("whatsapp", {
      accounts: [
        { ...number, lastErrorClass: "retained_events", failedEvents: true },
      ],
    });
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: actions }));
    expect(menuVerbs()).toEqual([
      en["connectors.whatsapp.checkSetup"],
      en["connectors.business.setup"],
      en["connectors.business.replaceCredentials"],
      en["connectors.tgbiz.changeReaders"],
      en["chatplan.menu"],
      en["connectors.capture.pause"],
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
      name: en["connectors.channel.setUpLabel"].replace(
        "{channel}",
        en["connectors.channel.whatsappNumber"],
      ),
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

describe("a write the server confirmed, then a failed refresh", () => {
  it("takes a disconnected account's row away", async () => {
    const options: Parameters<typeof mount>[1] = { accounts: [number] };
    mount("whatsapp", options);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: actions }));
    await user.click(
      screen.getByRole("button", { name: en["connectors.disconnect"] }),
    );
    const dialog = await screen.findByRole("dialog");
    options.listRefused = true;
    await user.click(
      within(dialog).getByRole("button", { name: en["connectors.disconnect"] }),
    );
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(
      screen.queryByRole("heading", { name: number.displayPhoneNumber }),
    ).toBeNull();
  });

  it("keeps a resumed account capturing, with Pause in its menu", async () => {
    const options: Parameters<typeof mount>[1] = {
      accounts: [
        {
          ...number,
          captureEnabled: false,
          lastReceivedAt: RECEIVED,
          lastProcessedAt: FILED_AFTER,
        },
      ],
    };
    mount("whatsapp", options);
    const user = userEvent.setup();
    const resume = await screen.findByRole("button", {
      name: en["connectors.capture.resume"],
    });
    options.listRefused = true;
    await user.click(resume);
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(badge(en["connectors.business.receiving"])).toHaveClass(
      "badge-success",
    );
    await user.click(screen.getByRole("button", { name: actions }));
    expect(menuVerbs()).toContain(en["connectors.capture.pause"]);
  });
});

describe("the rows the page passes in", () => {
  it("stay drawn when the account read fails with nothing kept", async () => {
    mount("whatsapp", {
      listRefused: true,
      children: <ProviderRow mark={null} name="Meta app" />,
    });
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(screen.getByRole("heading", { name: "Meta app" })).toBeVisible();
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
        await screen.findByRole("button", { name: rowActions(name) }),
      );
      await user.click(
        screen.getByRole("button", { name: en["connectors.disconnect"] }),
      );
      const dialog = await screen.findByRole("dialog");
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
      expect(screen.queryByRole("heading", { name })).toBeNull();
      expect(options.accounts).toEqual([]);
    },
  );

  it.each(cases)(
    "goes back to the %s row's menu on Cancel",
    async (provider, account, name) => {
      mount(provider, { accounts: [account] });
      const user = userEvent.setup();
      const menu = await screen.findByRole("button", {
        name: rowActions(name),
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

it("brings the row a Fix names into view and focus, and leaves the others", async () => {
  const other = {
    ...number,
    id: "wa-other",
    displayPhoneNumber: "+49 170 7654321",
  };
  window.location.hash = `#/settings/integrations/telegram?record=${number.id}`;
  try {
    mount("whatsapp", { accounts: [other, number] });
    const name = await screen.findByRole("heading", {
      name: number.displayPhoneNumber,
    });
    const named = name.closest(".messaging-row-named");
    await waitFor(() => expect(named).toHaveFocus());
    const otherName = screen.getByRole("heading", {
      name: other.displayPhoneNumber,
    });
    expect(otherName.closest(".messaging-row-named")).toBeNull();
  } finally {
    window.location.hash = "";
  }
});
