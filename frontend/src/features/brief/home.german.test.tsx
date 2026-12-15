/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { de } from "../../i18n/de";
import { en } from "../../i18n/en";
import type { Receipt } from "../../lib/handled";
import type { HomeDealRow } from "../../lib/homedeals";
import { jsonResponse, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import { meFixture } from "../../testing/mefixture";
import { automaticStageReceipt } from "../../testing/worklist.receiptreview.fixtures";
import { BriefScreen } from "./brief";
// The drawer loads on demand. Loaded here so its first import does not race a
// case's own waiters.
import "./home.drawer";
import { ChangeRow } from "./brief.doneforyou.change";
import { HomeRow } from "./home.row";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.location.hash = "";
});

// A German seller reads Home in German. The harness of the other Home suites
// renders English only, so this one wraps the same screen in a German locale.
function renderIn(locale: "de" | "en", ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(ui, {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial={locale}>{children}</LocaleProvider>
      </QueryClientProvider>
    ),
  });
}

const renderGerman = (ui: ReactNode) => renderIn("de", ui);

const inMinutes = (minutes: number) =>
  new Date(Date.now() + minutes * 60_000).toISOString();

const callRow = (
  state: HomeDealRow["state"],
  over: Partial<HomeDealRow> = {},
  id = "a",
) =>
  dealRow(id, state, {
    action: { kind: "call", label: { verb: "Call", object: "Mira" } },
    contact: {
      id: "c1",
      name: "Mira Kessler",
      has_phone: true,
      has_email: true,
      call: { permitted: true, verdict: "allowed", consent_recorded: true },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
    ...over,
  } as Partial<HomeDealRow>);

/** The static English sentences of Home and the drawer that German words them differently. */
function englishHomeSentences(): string[] {
  const german = de as Record<string, string>;
  return Object.entries(en as Record<string, string>)
    .filter(([key]) => key.startsWith("home.") || key.startsWith("brief.queue"))
    .filter(([, text]) => text.length >= 8 && !text.includes("{"))
    .filter(([key, text]) => german[key] !== text)
    .map(([, text]) => text);
}

function expectNoEnglish(root: HTMLElement) {
  expect(englishHomeSentences().length).toBeGreaterThan(50);
  const text = root.textContent ?? "";
  for (const sentence of englishHomeSentences()) {
    expect(text, `English sentence ${sentence}`).not.toContain(sentence);
  }
}

it("shows a German seller no English sentence on Home or in the drawer, except the buyer's own words", async () => {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [
            callRow("act_now", {
              due: { at: inMinutes(30), has_time: true, owner: "buyer" },
              source: {
                kind: "request",
                at: inMinutes(-90),
                party: { id: "p-mira", name: "Mira Kessler" },
              },
              sentence: {
                text: "Die Anfrage der Käuferseite ist heute fällig.",
                made_by: "rule",
                made_at: "2026-08-31T05:00:00Z",
              },
            }),
            dealRow("review", "review", {
              sentence: {
                text: "Zu diesem Deal ist etwas Neues eingegangen, das du noch nicht gesehen hast.",
                made_by: "rule",
                made_at: "2026-08-31T05:00:00Z",
              },
            }),
            dealRow("w", "waiting", {
              due: {
                at: inMinutes(60 * 30),
                has_time: false,
                owner: "margince",
              },
            }),
          ],
          [taskRow("t1", "Vertrag schicken")],
        ),
      ),
  });
  const user = userEvent.setup();
  renderGerman(<BriefScreen />);
  const count = await waitFor(() => {
    const line = document.getElementById("brief-today");
    if (!line?.textContent) throw new Error("the count sentence is not drawn");
    return line;
  });
  expect(count.textContent).toContain("2 Deals und 1 Aufgabe brauchen dich.");
  expect(document.body.textContent).toContain("Mira wollte:");
  expectNoEnglish(document.body);
  await user.click(await screen.findByRole("button", { name: "3 abarbeiten" }));
  expect(await screen.findByText(/\d noch offen/)).toBeTruthy();
  expectNoEnglish(document.body);
});

it("says the count in the singular for one deal, in German", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([dealRow("a", "act_now")])),
  });
  renderGerman(<BriefScreen />);
  const line = await waitFor(() => {
    const el = document.getElementById("brief-today");
    if (!el?.textContent) throw new Error("the count sentence is not drawn");
    return el;
  });
  expect(line.textContent).toContain("1 Deal braucht dich");
});

it("labels the buyer's quotation in the reader's language and never translates it", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { deal: ["read", "update"] } })),
  });
  const quoted = (customer_quote: string): Receipt => ({
    ...automaticStageReceipt,
    customer_quote,
  });
  const german = "Wir haben das Projekt leider abgesagt.";
  const mixed = "Wir brauchen das quote bis Freitag, please.";
  renderGerman(
    <ul>
      <ChangeRow receipt={quoted(german)} asOf="2026-09-13T08:00:00Z" />
      <ChangeRow
        receipt={{
          ...quoted(mixed),
          id: "01a00000-0000-7000-8000-000000000099",
        }}
        asOf="2026-09-13T08:00:00Z"
      />
    </ul>,
  );
  const labels = await screen.findAllByText(de["brief.done.customerWrote"]);
  expect(labels).toHaveLength(2);
  expect(screen.queryByText(en["brief.done.customerWrote"])).toBeNull();
  expect(screen.getByText(german).tagName).toBe("BLOCKQUOTE");
  expect(screen.getByText(mixed).tagName).toBe("BLOCKQUOTE");
});

it("labels a sentence the fixed rules wrote as such, in German", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([
          dealRow("w", "waiting", {
            sentence: {
              text: "Die Käuferseite ist am Zug.",
              made_by: "rule",
              made_at: "2026-08-31T05:00:00Z",
            },
          }),
        ]),
      ),
  });
  const user = userEvent.setup();
  renderGerman(<BriefScreen />);
  await user.click(await screen.findByRole("button", { name: / anzeigen$/ }));
  await user.click(await screen.findByRole("button", { name: "Deal w" }));
  const dialog = await screen.findByRole("dialog");
  expect(
    await within(dialog).findByText(de["home.detail.madeBy"]),
  ).toBeTruthy();
  expect(within(dialog).getByText(/^Nach einer festen Regel, /)).toBeTruthy();
  expect(within(dialog).queryByText(/By a fixed rule/)).toBeNull();
});

it("sends nothing to the buyer when Enter ends a German note in an outcome", async () => {
  const calls = stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([callRow("act_now")])),
    "POST /home/call-outcomes": () =>
      jsonResponse({
        status: "confirmation_needed",
        item: { kind: "deal", id: "a" },
        deal: null,
        attempts: 1,
        propose_email: false,
        window_cannot_be_met: false,
        close_proposal: {
          reason:
            "Die Käuferin hat sich für einen anderen Anbieter entschieden.",
        },
        receipt: null,
      }),
  });
  const user = userEvent.setup();
  renderGerman(<BriefScreen />);
  await user.click(await screen.findByRole("button", { name: "1 abarbeiten" }));
  await user.click(
    await screen.findByRole("button", { name: de["home.outcome.reached"] }),
  );
  await user.click(
    screen.getByRole("button", { name: de["home.outcome.notInterested"] }),
  );
  const note = screen.getByLabelText(new RegExp(de["home.outcome.reason"]));
  await user.type(
    note,
    "Die Käuferin hat sich für einen anderen Anbieter entschieden.{Enter}",
  );
  expect(await screen.findByText(/als verloren schließen\?/)).toBeTruthy();
  const writes = calls.filter((call) => call.method !== "GET");
  expect(writes.map((call) => call.path)).toEqual(["/home/call-outcomes"]);
  expect(writes[0]?.body).not.toHaveProperty("confirmed");
});

it("keeps the whole of a long German company and deal name, so two rows stay apart", () => {
  const prefix =
    "Süddeutsche Gesellschaft für Maschinenbau und Anlagentechnik mbH";
  renderGerman(
    <div>
      {["Rollout Nord", "Rollout Süd"].map((tail) => (
        <HomeRow
          key={tail}
          mark="waiting"
          title={`${prefix} ${tail}`}
          context="Donaueschingen"
          sentence="Die Käuferseite ist am Zug, und es liegt noch nichts Neues vor."
        />
      ))}
    </div>,
  );
  const titles = [...document.querySelectorAll(".home-row-title")].map(
    (el) => el.textContent,
  );
  expect(titles).toEqual([`${prefix} Rollout Nord`, `${prefix} Rollout Süd`]);
  const css = readFileSync("src/features/brief/home.css", "utf8");
  const rulesFor = (selector: RegExp) =>
    [...css.matchAll(/([^{}]*)\{([^}]*)\}/g)]
      .filter((rule) => selector.test(rule[1] ?? ""))
      .map((rule) => rule[2])
      .join("\n");
  const title = rulesFor(/\.home-row-title\b/);
  expect(title).not.toBe("");
  expect(title).not.toMatch(
    /overflow:\s*hidden|text-overflow|white-space:\s*nowrap/,
  );
  const line = rulesFor(/\.home-row-line\b/);
  expect(line).toMatch(/flex-wrap:\s*wrap/);
  expect(line).not.toMatch(/overflow:\s*hidden/);
});

/** The text of every leaf element on the page, the words a reader reads. */
function leafTexts(): Set<string> {
  const out = new Set<string>();
  for (const el of document.body.querySelectorAll("*")) {
    if (el.children.length > 0) continue;
    const text = el.textContent?.replace(/\s+/g, " ").trim();
    if (text) out.add(text);
  }
  return out;
}

// What the fixture itself supplies: names, titles and figures. They read the
// same in both languages, and are the only text allowed to match.
const FROM_THE_DATA =
  /^(The sentence for |Deals$|Leads$|Worklist$|Deal |Company |Lead |Vertrag|Mira|Felix|Anna|Jonas|Proposal|[\d\s.,:€$%+\-·]+$)/;

// The paper's nameplate and its state marks read alike in every language.
const SAME_IN_EVERY_LANGUAGE = new Set([de["home.daily.name"], "■", "◆", "*"]);

const everyState: HomeDealRow[] = [
  callRow("act_now", {
    name: "Deal act",
    due: { at: inMinutes(30), has_time: true, owner: "buyer" },
    source: {
      kind: "request",
      at: inMinutes(-90),
      party: { id: "p-mira", name: "Mira Kessler" },
    },
    colleague: {
      last_contact: {
        kind: "call",
        at: inMinutes(-300),
        by: { name: "Felix Roth" },
      },
      holder: { by: { name: "Anna Weber" }, at: inMinutes(-200) },
    },
    mail_coverage_partial: true,
  } as Partial<HomeDealRow>),
  callRow(
    "suggested",
    {
      name: "Deal suggested",
      source: { kind: "readiness", at: inMinutes(-600) },
      soft_signal: {
        kind: "start_date_asked",
        ref: { type: "activity", id: "x" },
      },
    } as Partial<HomeDealRow>,
    "s",
  ),
  dealRow("review", "review", {
    name: "Deal review",
    source: {
      kind: "exchange",
      at: inMinutes(-1500),
      party: { id: "p-jonas", name: "Jonas Keller" },
    },
  }),
  dealRow("scheduled", "scheduled", {
    name: "Deal scheduled",
    due: { at: inMinutes(60 * 30), has_time: false, owner: "margince" },
    source: { kind: "meeting", at: inMinutes(60 * 30) },
  }),
  dealRow("waiting", "waiting", {
    name: "Deal waiting",
    due: { at: inMinutes(60 * 50), has_time: false, owner: "seller" },
    source: { kind: "follow_up", at: inMinutes(-60 * 5) },
  }),
  dealRow("held", "act_now", {
    name: "Deal held",
    contact: {
      id: "c2",
      name: "Anna Weber",
      has_phone: false,
      has_email: false,
      call: { permitted: false, verdict: "blocked", consent_recorded: false },
      email: { permitted: false, verdict: "blocked", consent_recorded: false },
      missing: [],
    },
    action: undefined,
    amount_masked: true,
    source: { kind: "task", at: inMinutes(-30) },
  } as Partial<HomeDealRow>),
];

it("renders no rendered Home sentence in German that is the English one, for every state", async () => {
  const answerBody = () =>
    stubApi({
      "GET /me": () => jsonResponse(meFixture({ allow: { deal: ["read"] } })),
      "GET /home/deals": () =>
        jsonResponse(
          homeDeals(everyState, [taskRow("t1", "Vertrag schicken")]),
        ),
    });
  const read = async (locale: "de" | "en") => {
    cleanup();
    window.location.hash = "";
    answerBody();
    renderIn(locale, <BriefScreen />);
    await screen.findByText("Deal act");
    const home = leafTexts();
    window.location.hash = "#/home?queue=1";
    await screen.findByText(/\d (noch offen|left)/);
    return new Set([...home, ...leafTexts()]);
  };
  const english = await read("en");
  const german = await read("de");
  expect(english.size).toBeGreaterThan(25);
  const stayed = [...german].filter(
    (text) =>
      english.has(text) &&
      !FROM_THE_DATA.test(text) &&
      !SAME_IN_EVERY_LANGUAGE.has(text),
  );
  expect(stayed).toEqual([]);
});
