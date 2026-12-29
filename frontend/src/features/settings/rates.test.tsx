/** @vitest-environment happy-dom */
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
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { formatDate } from "../../format/format";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { useMe } from "../../lib/session";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { FxRatesCard } from "./rates";

// Each price sheet has three honest states, and a grant picks which one:
// WITHHELD without the object's read grant (fx_rate and ai_model_rate are
// admin/ops-only, so most roles land here), READ-ONLY with the read but no
// upsert — the table plus one caption, write affordances simply absent — and
// EDITABLE with a write verb on a full seat. The server stays the authority
// regardless; these cases pin what the card SAYS.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// Setting a rate is an UPSERT: it inserts on a (pair, day) the sheet has never
// carried and replaces the row when it has. The server admits the call on
// either write grant and then demands the specific one inside the transaction,
// so each card asks the same union — hence a `create`-only fixture and an
// `update`-only one both have to open the card they name.
//
// The read rides along in every write fixture because the two are separate
// grants and the card asks for each: a rate-setter who could not read the sheet
// would get the withheld card, and there would be no table to assert against.
const RATE_SETTER: GrantSpec = {
  fx_rate: ["read", "create"],
  ai_model_rate: ["read", "create"],
};

// A run of the price refresh both adds rows and updates them, so it takes both.
const PRICE_ADMIN: GrantSpec = {
  fx_rate: ["read", "create"],
  ai_model_rate: ["read", "create", "update"],
};

// Read on both objects, no write verb anywhere: the read-only state.
const RATE_READER: GrantSpec = {
  fx_rate: ["read"],
  ai_model_rate: ["read"],
};

// The card a heading names, so an affordance can be attributed to ONE sheet.
// Both cards spell "Refresh from sources" identically, and a screen-wide query
// for it cannot tell which card offered it — which is precisely the confusion
// a transposed `useCanUpsert` object would hide in.
function rateCard(title: string): HTMLElement {
  const card = screen.getByRole("heading", { name: title }).closest("section");
  if (!(card instanceof HTMLElement)) {
    throw new Error(`no rate card is headed "${title}"`);
  }
  return card;
}

// Every URL the cards asked for. A withheld card's defining property is that it
// requests NOTHING — a settled denial needs no round trip to be rendered — and
// no assertion about the DOM can show that; only the call log can.
function ratesBackend(allow: GrantSpec, seat: "full" | "read", urls: string[]) {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    urls.push(url);
    if (url.endsWith("/v1/me")) {
      return jsonResponse(meFixture({ allow, seat }));
    }
    if (url.includes("/v1/fx-rates")) {
      return jsonResponse({
        data: [
          {
            from_currency: "USD",
            to_currency: "EUR",
            rate: "0.9200000000",
            effective_date: "2026-07-23",
          },
        ],
      });
    }
    return jsonResponse({}, 404);
  });
}

function render(ui: ReactNode) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={qc}>
      <LocaleProvider>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

/** Shows once /me is in, for the case where the card itself requests nothing. */
function GrantsRead() {
  return useMe().data === undefined ? null : <p>grants read</p>;
}

// One mount, and the request log it produced.
function mount(
  allow: GrantSpec,
  seat: "full" | "read" = "full",
): { urls: string[] } {
  const urls: string[] = [];
  vi.stubGlobal("fetch", ratesBackend(allow, seat, urls));
  render(
    <>
      <FxRatesCard />
      <GrantsRead />
    </>,
  );
  return { urls };
}

describe("the currency rate sheet", () => {
  beforeEach(() => {
    globalThis.localStorage?.setItem("margince.workspaceSlug", "acme");
  });

  it("renders the currency sheet with its current rows", async () => {
    mount(RATE_SETTER);
    // trimDecimal turns the numeric(20,10) value into a readable 0.92.
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    expect(screen.getByText("0.92")).toBeTruthy();
    // The day a rate takes effect reads like every other date in Settings,
    // never as the stored ISO string.
    const fx = rateCard("Currency rates");
    expect(
      within(fx).getByText(formatDate("2026-07-23", "en", browserZone())),
    ).toBeTruthy();
    expect(within(fx).queryByText("2026-07-23")).toBeNull();

    // The table's name says which rates these are; its headers name columns.
    expect(
      within(fx).getByRole("table", {
        name: en["settings.rates.fxTableLabel"],
      }),
    ).toBeTruthy();
  });

  // The dialogs are where a rate is authored, and every box in them is named by
  // a `Field` that owns the input's id. `getByLabelText` is the assertion that
  // the two are wired: a label pointing at nothing cannot be found this way,
  // which is exactly what a hand-rolled `htmlFor` gets wrong silently.
  it("names every box in the currency-rate dialog", async () => {
    const user = userEvent.setup();
    mount(RATE_SETTER);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());

    await user.click(
      within(rateCard(en["settings.rates.fxTitle"])).getByRole("button", {
        name: "Set rate",
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("textbox", { name: "From" })).toBeTruthy();
    expect(
      within(dialog).getByRole("textbox", {
        name: en["settings.rates.rateToBase"],
      }),
    ).toBeTruthy();
    expect(
      within(dialog).getByRole("textbox", { name: "Effective" }),
    ).toBeTruthy();
    // An empty dialog says on each required box what it needs, sends nothing,
    // and puts the reader on the first one.
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(await within(dialog).findByText("From is required.")).toBeTruthy();
    expect(
      within(dialog).getByText("Rate (to base currency) is required."),
    ).toBeTruthy();
    await waitFor(() =>
      expect(document.activeElement).toBe(
        within(dialog).getByRole("textbox", { name: "From" }),
      ),
    );
  });

  it("dates a currency rate on the day picked from the calendar", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-07-20T12:00:00Z"));
    const urls: string[] = [];
    const backend = ratesBackend(RATE_SETTER, "full", urls);
    const posted: unknown[] = [];
    vi.stubGlobal("fetch", async (input: Request) => {
      if (input.method === "POST") posted.push(await input.clone().json());
      return backend(input);
    });
    const user = userEvent.setup();
    render(<FxRatesCard />);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());

    await user.click(
      within(rateCard(en["settings.rates.fxTitle"])).getByRole("button", {
        name: "Set rate",
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await user.type(dialog.getByRole("textbox", { name: "From" }), "GBP");
    await user.type(
      dialog.getByRole("textbox", { name: en["settings.rates.rateToBase"] }),
      "1.17",
    );
    await user.click(dialog.getByRole("button", { name: /^Choose date/ }));
    await user.click(
      await screen.findByRole("button", { name: "Friday, 24 July 2026" }),
    );
    await user.click(dialog.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(posted).toEqual([
        { from_currency: "GBP", rate: "1.17", effective_date: "2026-07-24" },
      ]),
    );
  });

  // A rate is read by the shared parser and sent as decimal text. A comma is
  // the decimal sign, and the digits are kept as written.
  it("sends a currency rate typed with a comma as a plain decimal", async () => {
    const backend = ratesBackend(RATE_SETTER, "full", []);
    const posted: unknown[] = [];
    vi.stubGlobal("fetch", async (input: Request) => {
      if (input.method === "POST") posted.push(await input.clone().json());
      return backend(input);
    });
    const user = userEvent.setup();
    render(<FxRatesCard />);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    await user.click(
      within(rateCard(en["settings.rates.fxTitle"])).getByRole("button", {
        name: "Set rate",
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await user.type(dialog.getByRole("textbox", { name: "From" }), "GBP");
    const rate = dialog.getByRole("textbox", {
      name: en["settings.rates.rateToBase"],
    });
    await user.type(rate, "1.170,5");
    expect(
      dialog.getByText(
        "Enter the number without thousands separators, such as 1234.5.",
      ),
    ).toBeTruthy();
    await user.clear(rate);
    await user.type(rate, "0,00000012");
    await user.click(dialog.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(posted).toMatchObject([
        { from_currency: "GBP", rate: "0.00000012" },
      ]),
    );
  });

  // The checks the server makes that need no database run before sending, in
  // the words the server's refusal gets.
  it("refuses a code that is no currency, the base currency and a rate of zero before sending", async () => {
    const backend = ratesBackend(RATE_SETTER, "full", []);
    const posted: unknown[] = [];
    vi.stubGlobal("fetch", async (input: Request) => {
      if (input.method === "POST") posted.push(await input.clone().json());
      if (input.url.endsWith("/v1/installation/settings")) {
        return jsonResponse({ base_currency: "EUR" });
      }
      return backend(input);
    });
    const user = userEvent.setup();
    render(<FxRatesCard />);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    await user.click(
      within(rateCard(en["settings.rates.fxTitle"])).getByRole("button", {
        name: "Set rate",
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    const from = dialog.getByRole("textbox", { name: "From" });
    await user.type(from, "ZZZ");
    await user.type(
      dialog.getByRole("textbox", { name: en["settings.rates.rateToBase"] }),
      "0",
    );
    await user.click(dialog.getByRole("button", { name: "Save" }));
    expect(
      await dialog.findByText(en["settings.rates.fromNotCurrency"]),
    ).toBeTruthy();
    expect(dialog.getByText(en["settings.rates.rateNotPositive"])).toBeTruthy();
    expect(from.getAttribute("aria-invalid")).toBe("true");

    await user.clear(from);
    expect(dialog.queryByText(en["settings.rates.fromNotCurrency"])).toBeNull();
    await user.type(from, "eur");
    await user.click(dialog.getByRole("button", { name: "Save" }));
    expect(
      await dialog.findByText(en["settings.rates.fromIsBase"]),
    ).toBeTruthy();
    expect(posted).toEqual([]);
  });

  it("puts the server's refusal of a past date on the Effective field", async () => {
    const backend = ratesBackend(RATE_SETTER, "full", []);
    vi.stubGlobal("fetch", async (input: Request) => {
      if (input.method === "POST") {
        return jsonResponse(
          {
            status: 422,
            code: "validation_error",
            detail: "effective_date cannot be in the past",
            details: {
              errors: [
                {
                  field: "effective_date",
                  code: "fx_rate_past",
                  message: "effective_date cannot be in the past",
                },
              ],
            },
          },
          422,
        );
      }
      return backend(input);
    });
    const user = userEvent.setup();
    render(<FxRatesCard />);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    await user.click(
      within(rateCard(en["settings.rates.fxTitle"])).getByRole("button", {
        name: "Set rate",
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await user.type(dialog.getByRole("textbox", { name: "From" }), "GBP");
    await user.type(
      dialog.getByRole("textbox", { name: en["settings.rates.rateToBase"] }),
      "1.17",
    );
    await user.click(dialog.getByRole("button", { name: "Save" }));
    expect(await dialog.findByText(en["settings.rates.pastDate"])).toBeTruthy();
    const effective = dialog.getByRole("textbox", { name: "Effective" });
    await waitFor(() => expect(document.activeElement).toBe(effective));
    expect(dialog.queryByText(/cannot be in the past/)).toBeNull();
    expect(dialog.queryByText(en["settings.rates.notSaved"])).toBeNull();
  });

  it("shows write affordances for an admin", async () => {
    mount(PRICE_ADMIN);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    expect(screen.getByRole("button", { name: "Set rate" })).toBeTruthy();
    // The currency sheet's refresh asks for proposals.
    expect(
      screen.getAllByRole("button", { name: en["settings.rates.refresh"] }),
    ).toHaveLength(1);
    // And nothing about reading is withheld or read-only for them.
    expect(screen.queryByText(/your role cannot change rates/i)).toBeNull();
  });

  // The button runs the refresh inline, so its answer lands on the sheet it
  // wrote: how many prices moved, and which vendors could not be asked.
  it("asks before removing a currency, then sends the delete", async () => {
    const user = userEvent.setup();
    const backend = ratesBackend(
      { fx_rate: ["read", "create", "update"] },
      "full",
      [],
    );
    vi.stubGlobal("fetch", backend);
    render(<FxRatesCard />);
    await user.click(await screen.findByRole("button", { name: "Remove USD" }));
    const deletes = () =>
      backend.mock.calls.filter(
        ([input]) => input instanceof Request && input.method === "DELETE",
      );
    expect(deletes()).toHaveLength(0);
    expect(screen.getByText("Remove the USD rate?")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(deletes()).toHaveLength(1));
    const [sent] = deletes()[0] ?? [];
    expect(sent instanceof Request ? sent.url : "").toMatch(
      /\/v1\/fx-rates\/USD$/,
    );
  });

  it("offers no Remove on a rate-setter without the update grant", async () => {
    mount(RATE_SETTER);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    expect(screen.queryByRole("button", { name: "Remove USD" })).toBeNull();
  });

  it("hides write affordances for a role granted the read alone", async () => {
    mount(RATE_READER);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());
    expect(screen.queryByRole("button", { name: "Set rate" })).toBeNull();
  });

  // One object at a time. A fixture that grants both sheets at once cannot tell
  // a correct binding from a transposed one, so each case below grants the write
  // on exactly one. `ai-price-sheet.test.tsx` holds the model sheet to the same
  // grants.
  it("opens on an fx_rate create grant", async () => {
    mount({ fx_rate: ["read", "create"], ai_model_rate: ["read"] });
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());

    const fx = rateCard("Currency rates");
    expect(within(fx).getByRole("button", { name: "Set rate" })).toBeTruthy();
    expect(
      within(fx).getByRole("button", { name: en["settings.rates.refresh"] }),
    ).toBeTruthy();
  });

  it("stays read-only on an ai_model_rate update grant", async () => {
    mount({ fx_rate: ["read"], ai_model_rate: ["read", "update"] });
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());

    const fx = rateCard("Currency rates");
    expect(within(fx).getByText("USD")).toBeTruthy();
    expect(within(fx).queryByRole("button", { name: "Set rate" })).toBeNull();
    expect(
      within(fx).queryByRole("button", { name: en["settings.rates.refresh"] }),
    ).toBeNull();
  });

  it("offers no write affordance for a read-only grant, and says so once", async () => {
    // A read grant is not an absent one: the object IS in the snapshot, with
    // every write verb false. A card that checked only for the object's
    // presence would open here.
    mount(RATE_READER);
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());

    expect(screen.queryByRole("button", { name: "Set rate" })).toBeNull();
    expect(
      screen.queryAllByRole("button", { name: en["settings.rates.refresh"] }),
    ).toEqual([]);

    // The read-only posture is stated, and the withheld reason is not. Stacking
    // both would explain one denial twice, two ways.
    expect(
      within(rateCard(en["settings.rates.fxTitle"])).getByText(
        /your role cannot change rates/i,
      ),
    ).toBeTruthy();
    expect(
      screen.queryByText(/only an administrator or operations user can see/i),
    ).toBeNull();
  });

  // Withheld, not absent. Currency rates sits on the Company page a
  // read_only seat now opens for its other cards, so a sheet that vanished
  // would read as "this installation converts nothing" — and a sheet that
  // fetched its list in order to render the 403 would read as a broken page
  // with a Retry that can only be refused again.
  it("withholds the sheet without fx_rate:read and requests no rates", async () => {
    const { urls } = mount({ ai_model_rate: ["read"] });

    // Awaited on the grants themselves: the card also shows the notice while
    // /me is in flight, and the request log says nothing until then.
    expect(await screen.findByText("grants read")).toBeTruthy();
    expect(
      screen.getByText(
        /only an administrator or operations user can see currency rates/i,
      ),
    ).toBeTruthy();
    const fx = rateCard("Currency rates");
    expect(within(fx).queryByText("USD")).toBeNull();
    // Not the table with an empty body either: the withheld card draws no
    // sheet at all.
    expect(within(fx).queryByRole("table")).toBeNull();
    // One explanation, not two: the read-only caption belongs to a sheet the
    // reader may actually read.
    expect(within(fx).queryByText(/your role cannot change rates/i)).toBeNull();
    expect(urls.some((url) => url.includes("/v1/fx-rates"))).toBe(false);
  });

  it("reads its rates without ai_model_rate:read", async () => {
    const { urls } = mount({ fx_rate: ["read"] });

    expect(await screen.findByText("USD")).toBeTruthy();
    expect(urls.some((url) => url.includes("/v1/fx-rates"))).toBe(true);
  });

  // The read SEAT is a write ceiling, not a read one (A62/ADR-0047): the server
  // clamps it on the HTTP method, so this grant still reads the sheet. The
  // card must therefore reach for the read grant alone when it decides whether
  // to withhold — telling an admin looking at the table that only an admin may
  // see it would be a lie about which permission ran out.
  it("keeps the sheet readable for a rate-setter on a read seat", async () => {
    mount(RATE_SETTER, "read");
    await waitFor(() => expect(screen.getByText("USD")).toBeTruthy());

    expect(
      screen.queryByText(/only an administrator or operations user can see/i),
    ).toBeNull();
    expect(
      within(rateCard(en["settings.rates.fxTitle"])).getByText(
        /your role cannot change rates/i,
      ),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Set rate" })).toBeNull();
  });
});
