// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import {
  ToastProvider,
  ToastRegion,
  useToast,
} from "../../design-system/toast";
import { formatTimeOfDay } from "../../format/format.dates";
import { translate } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ChatIdentitiesPanel } from "./chatidentities";
import { settingsSectionKeys } from "./settingssections";

type Identity = components["schemas"]["ChatIdentity"];
type CompanyAccount = components["schemas"]["ChatCompanyAccount"];
type Network = Identity["network"];

const NOW = Date.parse("2026-03-02T09:00:00Z");
const MINUTE = 60_000;
const at = (minutes: number) => new Date(NOW + minutes * MINUTE).toISOString();
const CONFIRMED: Identity = {
  network: "whatsapp",
  account_hint: "…4567",
  verified_at: at(-60),
};

const NUMBER = "+49 30 1234567";
const COMPANY: CompanyAccount[] = [
  { network: "whatsapp", label: NUMBER },
  { network: "telegram", label: "@acme_bot" },
  { network: "zalo", label: "Acme Vietnam" },
];

// The server's side of the card: what it lists now, and the writes it took.
let listed: Identity[];
let company: CompanyAccount[];
let writes: string[];
let refuseWrites: boolean;
let refuseReads: boolean;

const say = (key: MessageKey, params?: Record<string, string>) =>
  translate("en", key, params);

const verb = (key: MessageKey, name = "WhatsApp") =>
  say("table.rowVerb", { verb: say(key), name });

const button = (key: MessageKey, name?: string) =>
  screen.getByRole("button", { name: verb(key, name) });

const clock = (iso: string) => formatTimeOfDay(iso, "en", FIXTURE_TIMEZONE);

function list(row: Identity | null, network: Network = "whatsapp") {
  listed = [
    ...listed.filter((other) => other.network !== network),
    ...(row ? [row] : []),
  ];
}

function answerStart(network: Network) {
  return () => {
    writes.push(`POST ${network}`);
    if (refuseWrites) return jsonResponse({ status: 500 }, 500);
    const expires_at = new Date(Date.now() + 10 * MINUTE).toISOString();
    list({ network, expires_at }, network);
    return jsonResponse({ network, code: "K7M2QX9A", expires_at });
  };
}

function answerRemove(network: Network) {
  return () => {
    writes.push(`DELETE ${network}`);
    if (refuseWrites) return jsonResponse({ status: 500 }, 500);
    list(null, network);
    return new Response(null, { status: 204 });
  };
}

/** Drops the code and answers what is left, as the server does. */
function answerCancel(network: Network) {
  return () => {
    writes.push(`DELETE ${network} code`);
    if (refuseWrites) return jsonResponse({ status: 500 }, 500);
    const confirmed = listed.find(
      (row) => row.network === network && row.account_hint,
    );
    list(confirmed ?? null, network);
    return jsonResponse(confirmed ?? { network });
  };
}

function Card() {
  return <ChatIdentitiesPanel toast={useToast()} />;
}

async function open(grants: Parameters<typeof meRoute>[0] = {}) {
  installFetchStub({
    "GET /me": meRoute(grants),
    "GET /me/chat-identities": () =>
      refuseReads
        ? jsonResponse({ status: 503 }, 503)
        : jsonResponse({ data: listed, company_accounts: company }),
    "POST /me/chat-identities/whatsapp": answerStart("whatsapp"),
    "POST /me/chat-identities/telegram": answerStart("telegram"),
    "POST /me/chat-identities/zalo": answerStart("zalo"),
    "DELETE /me/chat-identities/whatsapp": answerRemove("whatsapp"),
    "DELETE /me/chat-identities/whatsapp/code": answerCancel("whatsapp"),
  });
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <StoryProviders>
      <ViewerZoneProvider zone={FIXTURE_TIMEZONE}>
        <ToastProvider>
          <Card />
          <ToastRegion />
        </ToastProvider>
      </ViewerZoneProvider>
    </StoryProviders>,
  );
  await pass(0);
  return user;
}

/** Lets `ms` go by on the test's clock, with the reads and ticks due in it. */
async function pass(ms: number) {
  await act(() => vi.advanceTimersByTimeAsync(ms + 50));
}

beforeEach(() => {
  vi.useFakeTimers({ now: NOW, shouldAdvanceTime: true });
  listed = [];
  company = COMPANY;
  writes = [];
  refuseWrites = false;
  refuseReads = false;
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("shows the code with where to send it and until when", async () => {
  const user = await open();

  await user.click(button("account.chatGetCode"));
  await pass(0);

  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();
  expect(
    screen.getByText(
      say("account.chatCode", {
        network: "WhatsApp",
        accounts: NUMBER,
        time: clock(at(10)),
      }),
    ),
  ).toBeInTheDocument();
  expect(screen.getByText(say("account.chatStatusWaiting"))).toBeVisible();
  expect(writes).toEqual(["POST whatsapp"]);
});

it("takes a code off the screen when its time is up, with no answer from the server", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);
  // The list keeps serving the row, as a tab that is offline keeps its last read.
  await pass(9 * MINUTE);
  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();

  await pass(MINUTE + 1000);

  expect(screen.queryByText("K7M2QX9A")).toBeNull();
  expect(screen.getByText(say("account.chatExpired"))).toBeInTheDocument();
  expect(screen.queryByText(say("account.chatStatusWaiting"))).toBeNull();
  expect(button("account.chatGetCode")).toBeInTheDocument();
});

it("hides its code once a newer one was asked for in another tab", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  list({ network: "whatsapp", expires_at: at(14) });
  await pass(3000);

  expect(screen.queryByText("K7M2QX9A")).toBeNull();
  expect(
    screen.getByText(
      say("account.chatWaiting", {
        network: "WhatsApp",
        accounts: NUMBER,
        time: clock(at(14)),
      }),
    ),
  ).toBeInTheDocument();
});

it("keeps its code when the list spells the same instant another way", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  listed = listed.map((row) => ({
    ...row,
    expires_at: row.expires_at?.replace("Z", "+00:00"),
  }));
  await pass(3000);

  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();
});

it("keeps a fresh code through a read that began before it", async () => {
  const waiting: Identity = { network: "telegram", expires_at: at(10) };
  listed = [waiting];
  const user = await open();
  let answerOldRead: (answer: Response) => void = () => {
    throw new Error("no read is running");
  };
  const stub = globalThis.fetch;
  globalThis.fetch = () =>
    new Promise((resolve) => {
      answerOldRead = resolve;
    });
  await pass(3000);
  globalThis.fetch = stub;

  await user.click(button("account.chatGetCode"));
  await pass(0);
  answerOldRead(jsonResponse({ data: [waiting], company_accounts: company }));
  await pass(0);

  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();
});

it("offers a new code and Cancel for a code asked for before a reload", async () => {
  listed = [{ network: "whatsapp", expires_at: at(8) }];
  const user = await open();
  expect(
    screen.getByText(
      say("account.chatWaiting", {
        network: "WhatsApp",
        accounts: NUMBER,
        time: clock(at(8)),
      }),
    ),
  ).toBeInTheDocument();
  expect(button("account.chatCancel")).toBeInTheDocument();

  await user.click(button("account.chatGetNewCode"));
  await pass(0);

  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();
});

it("cancels a waiting code and says so", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  await user.click(button("account.chatCancel"));
  await pass(0);

  expect(writes).toEqual(["POST whatsapp", "DELETE whatsapp code"]);
  expect(screen.getByText(say("account.chatCanceled"))).toBeInTheDocument();
  expect(screen.queryByText("K7M2QX9A")).toBeNull();
  await pass(10 * MINUTE);
  expect(screen.queryByText(say("account.chatExpired"))).toBeNull();
});

it("removes a confirmed account and says so", async () => {
  listed = [CONFIRMED];
  const user = await open();
  expect(screen.getByText("…4567")).toBeInTheDocument();
  expect(screen.getByText(say("account.chatStatusConfirmed"))).toBeVisible();

  await user.click(button("account.chatRemove"));
  await pass(0);

  expect(writes).toEqual(["DELETE whatsapp"]);
  expect(screen.getByText(say("account.chatRemoved"))).toBeInTheDocument();
  expect(button("account.chatGetCode")).toBeInTheDocument();
});

const confirmedToast = () =>
  screen.queryByText(
    say("account.chatConfirmedToast", { network: "WhatsApp" }),
  );

it("says once that a waiting account is confirmed", async () => {
  listed = [{ network: "whatsapp", expires_at: at(10) }];
  await open();

  listed = [CONFIRMED];
  await pass(3000);
  expect(confirmedToast()).toBeInTheDocument();

  await pass(MINUTE);
  expect(confirmedToast()).toBeNull();
});

it("says nothing about an account that was confirmed before the page opened", async () => {
  listed = [CONFIRMED];
  await open();
  await pass(3000);
  expect(confirmedToast()).toBeNull();
});

it("says in the row that no code came", async () => {
  refuseWrites = true;
  const user = await open();

  await user.click(button("account.chatGetCode"));
  await pass(0);

  expect(screen.getByRole("alert")).toHaveTextContent(
    say("account.chatFailed"),
  );
  expect(button("account.chatGetCode")).toBeInTheDocument();
});

it("drops a refused new code once the account is confirmed", async () => {
  listed = [{ network: "whatsapp", expires_at: at(8) }];
  refuseWrites = true;
  const user = await open();
  await user.click(button("account.chatGetNewCode"));
  await pass(0);
  expect(screen.getByRole("alert")).toBeInTheDocument();

  listed = [CONFIRMED];
  await pass(3000);

  expect(button("account.chatRemove")).toBeInTheDocument();
  expect(screen.queryByRole("alert")).toBeNull();
});

it("says in the row that an account was not removed, until it is", async () => {
  listed = [CONFIRMED];
  refuseWrites = true;
  const user = await open();
  await user.click(button("account.chatRemove"));
  await pass(0);
  expect(screen.getByRole("alert")).toHaveTextContent(
    say("account.chatFailed"),
  );

  refuseWrites = false;
  await user.click(button("account.chatRemove"));
  await pass(0);
  expect(screen.queryByRole("alert")).toBeNull();
  expect(button("account.chatGetCode")).toBeInTheDocument();
});

it.each<[string, Identity]>([
  ["was confirmed", CONFIRMED],
  ["expired", { network: "whatsapp", expires_at: at(-1) }],
])("drops a refused Cancel once the code %s", async (_, row) => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);
  refuseWrites = true;
  await user.click(button("account.chatCancel"));
  await pass(0);
  expect(screen.getByRole("alert")).toBeInTheDocument();

  if (row.expires_at) await pass(10 * MINUTE);
  listed = [row];
  await pass(3000);

  expect(screen.queryByRole("alert")).toBeNull();
});

it("tells the member what a confirmed Zalo account is for, on its row alone", async () => {
  listed = [
    CONFIRMED,
    { ...CONFIRMED, network: "telegram" },
    { ...CONFIRMED, network: "zalo" },
  ];
  await open();
  const [line, ...others] = screen.getAllByText(
    say("account.chatZaloSubmissionHelp"),
  );
  expect(others).toEqual([]);
  expect(line?.closest(".provider-row")).toContainElement(
    button("account.chatRemove", "Zalo"),
  );
});

it("keeps the code through a refresh that fails", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  refuseReads = true;
  await pass(3000);

  expect(screen.getByRole("alert")).toBeInTheDocument();
  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();
});

it("forgets a code that was canceled in another tab", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  list(null);
  await pass(3000);
  expect(screen.queryByText("K7M2QX9A")).toBeNull();
  await pass(10 * MINUTE);

  expect(screen.queryByText(say("account.chatExpired"))).toBeNull();
});

it("says the code expired when the list dropped it just before", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(9 * MINUTE + 50_000);

  list(null);
  await pass(15_000);

  expect(screen.getByText(say("account.chatExpired"))).toBeInTheDocument();
});

it("says a code asked for before a reload expired when the list dropped it just before", async () => {
  listed = [{ network: "whatsapp", expires_at: at(1) }];
  await open();
  await pass(50_000);

  listed = [];
  await pass(3000);

  expect(screen.getByText(say("account.chatExpired"))).toBeInTheDocument();
  expect(button("account.chatGetCode")).toBeInTheDocument();
});

it.each(["", "soon"])(
  "takes an end time of %j as passed",
  async (expires_at) => {
    listed = [{ network: "whatsapp", expires_at }];
    await open();

    expect(screen.getByText(say("account.chatExpired"))).toBeInTheDocument();
    expect(button("account.chatGetCode")).toBeInTheDocument();
  },
);

it("describes Copy code by where to send the code and until when", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  expect(button("account.chatCodeCopy")).toHaveAccessibleDescription(
    say("account.chatCode", {
      network: "WhatsApp",
      accounts: NUMBER,
      time: clock(at(10)),
    }),
  );
});

it("moves focus to Copy code, and back to Get code once the code is gone", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);
  expect(button("account.chatCodeCopy")).toHaveFocus();

  await pass(10 * MINUTE + 1000);
  expect(button("account.chatGetCode")).toHaveFocus();

  await user.click(button("account.chatGetCode"));
  await pass(0);
  await user.click(button("account.chatCancel"));
  await pass(0);
  expect(button("account.chatGetCode")).toHaveFocus();
});

it("moves focus to the card's title when the account is confirmed", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);

  listed = [CONFIRMED];
  await pass(3000);

  expect(
    screen.getByRole("heading", { name: say("account.chatGroup") }),
  ).toHaveFocus();
});

it("moves focus to the title, not to Remove, when an expired code was accepted", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(10 * MINUTE);
  expect(button("account.chatGetCode")).toHaveFocus();

  listed = [CONFIRMED];
  await pass(3000);

  expect(button("account.chatRemove")).toBeInTheDocument();
  expect(
    screen.getByRole("heading", { name: say("account.chatGroup") }),
  ).toHaveFocus();
  expect(confirmedToast()).toBeInTheDocument();
});

it("leaves focus alone when a row changes that did not hold it", async () => {
  listed = [{ network: "whatsapp", expires_at: at(10) }];
  await open();
  button("account.chatGetCode", "Telegram").focus();

  listed = [CONFIRMED];
  await pass(3000);

  expect(button("account.chatGetCode", "Telegram")).toHaveFocus();
});

it("names each row's verb after its network", async () => {
  await open();
  const names = screen
    .getAllByRole("button")
    .map((control) => control.getAttribute("aria-label"));
  expect(names).toEqual(
    ["WhatsApp", "Telegram", "Zalo"].map((name) =>
      verb("account.chatGetCode", name),
    ),
  );
});

it("offers every network it draws to the settings search", async () => {
  await open();
  const drawn = screen
    .getAllByRole("heading", { level: 3 })
    .map((heading) => heading.textContent);
  expect(drawn).toHaveLength(3);
  expect(settingsSectionKeys("account").map((key) => say(key))).toEqual(
    expect.arrayContaining(drawn),
  );
});

it("links to Messaging accounts for a reader who may open Integrations", async () => {
  await open({ channel_connection: ["read", "create", "update", "delete"] });
  const card = screen.getByRole("region", { name: say("account.chatGroup") });
  expect(
    within(card).getByRole("button", { name: say("account.chatAdminOpen") }),
  ).toBeInTheDocument();
});

it("says nothing of Messaging accounts to a reader who may not", async () => {
  await open({ capture_settings: ["read", "update"] });
  expect(button("account.chatGetCode")).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: say("account.chatAdminOpen") }),
  ).toBeNull();
});

const row = (name: string) => {
  const found = screen
    .getByRole("heading", { level: 3, name })
    .closest<HTMLElement>(".provider-row");
  if (!found) throw new Error(`${name} has no row`);
  return within(found);
};

it("names the accounts a code goes to before one is asked for", async () => {
  company = [...COMPANY, { network: "whatsapp", label: "+49 89 7654321" }];
  await open();

  expect(
    row("WhatsApp").getByText(
      say("account.chatSendTo", { accounts: `${NUMBER} or +49 89 7654321` }),
    ),
  ).toBeInTheDocument();
  expect(
    row("Telegram").getByText(
      say("account.chatSendTo", { accounts: "@acme_bot" }),
    ),
  ).toBeInTheDocument();
});

it("offers no code on a network where the company has no account", async () => {
  company = COMPANY.filter((account) => account.network !== "zalo");
  await open();

  expect(
    row("Zalo").getByText(
      say("account.chatNoCompanyAccount", { network: "Zalo" }),
    ),
  ).toBeInTheDocument();
  expect(row("Zalo").queryByRole("button")).toBeNull();
  expect(button("account.chatGetCode", "Telegram")).toBeInTheDocument();
});

it("leaves only Cancel on a waiting code once the company account is gone", async () => {
  company = [];
  listed = [{ network: "whatsapp", expires_at: at(8) }];
  await open();

  expect(
    row("WhatsApp")
      .getAllByRole("button")
      .map((control) => control.getAttribute("aria-label")),
  ).toEqual([verb("account.chatCancel")]);
});

it("keeps Remove on a confirmed account with no company account", async () => {
  company = [];
  listed = [CONFIRMED];
  await open();

  expect(button("account.chatRemove")).toBeInTheDocument();
  expect(
    row("WhatsApp").queryByText(
      say("account.chatNoCompanyAccount", { network: "WhatsApp" }),
    ),
  ).toBeNull();
});

it.each([
  ["WhatsApp", "https://wa.me/49301234567?text=K7M2QX9A"],
  ["Telegram", "https://t.me/acme_bot"],
])(
  "opens %s at the company account, with the code only where it is seen",
  async (name, href) => {
    const user = await open();
    await user.click(button("account.chatGetCode", name));
    await pass(0);

    expect(
      row(name).getByRole("link", {
        name: new RegExp(say("account.chatOpen", { network: name })),
      }),
    ).toHaveAttribute("href", href);
  },
);

it.each([
  ["Zalo, which takes no code in an address", COMPANY, "Zalo"],
  [
    "a WhatsApp label that is no full number",
    [{ network: "whatsapp", label: "Front desk" }] satisfies CompanyAccount[],
    "WhatsApp",
  ],
])("offers no link for %s", async (_, accounts, name) => {
  company = accounts;
  const user = await open();
  await user.click(button("account.chatGetCode", name));
  await pass(0);

  expect(screen.getByText("K7M2QX9A")).toBeInTheDocument();
  expect(row(name).queryByRole("link")).toBeNull();
});

it("keeps an account that was confirmed just before Cancel", async () => {
  const user = await open();
  await user.click(button("account.chatGetCode"));
  await pass(0);
  listed = [CONFIRMED];

  await user.click(button("account.chatCancel"));
  await pass(0);

  expect(writes).toEqual(["POST whatsapp", "DELETE whatsapp code"]);
  expect(button("account.chatRemove")).toBeInTheDocument();
  expect(confirmedToast()).toBeInTheDocument();
  expect(screen.queryByText(say("account.chatCanceled"))).toBeNull();
});
